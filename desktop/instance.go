package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
	bolterrors "go.etcd.io/bbolt/errors"
)

// One running mxklab per data folder (W153). The catalog is one process's at a time (W35), so a second start on the same
// folder cannot open a window of its own: it asks the first to show its window, and ends. Another folder (-data) is
// another mxklab.
//
// The lock says who is first, and the system drops it with the process, so nothing stale is left to clear by hand. The
// socket is how the second start speaks to the first; where it is, the first writes in the folder, and only the holder
// of the lock makes or removes either.
type instance struct {
	// show has a value when another start has asked for the window; several that come before it is taken are one.
	show chan struct{}
	// problem is why later starts cannot be answered, for the caller to log; nil when they can.
	problem  error
	lock     *bolt.DB
	listener net.Listener
	address  string // the file that says where the socket is
	private  string // the folder made for the socket, "" when it is in the data folder
	stop     sync.Once
}

const (
	instanceLockFile = "instance.lock"
	instanceAddrFile = "instance.addr"
	instanceAsk      = "show\n"
	instanceAnswer   = "ok\n"
	// what a socket's path may be long, a little under the smallest limit of the systems we build for
	maxSocketPath = 100
)

// errNotAnswering: the folder is taken, and whoever has it did not answer.
var errNotAnswering = errors.New("mxklab is already running on this folder and does not answer")

// claimInstance makes this process the mxklab of the data folder. When there is one already it is asked to show its
// window and nil is returned with no error: the caller then has nothing left to do. A first one that is still starting,
// or still ending, is waited for, up to wait.
func claimInstance(dir string, wait time.Duration) (*instance, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	address := filepath.Join(dir, instanceAddrFile)
	for end := time.Now().Add(wait); ; {
		lock, err := bolt.Open(filepath.Join(dir, instanceLockFile), 0o600, &bolt.Options{Timeout: 100 * time.Millisecond})
		if err == nil {
			i := &instance{show: make(chan struct{}, 1), lock: lock, address: address}
			i.problem = i.listen(dir)
			return i, nil
		}
		if !errors.Is(err, bolterrors.ErrTimeout) {
			return nil, fmt.Errorf("instance lock: %w", err)
		}
		if askToShow(address) {
			return nil, nil
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("%w (%s): close it, or end its process, and start again", errNotAnswering, dir)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// listen answers later starts. Without the socket the app still runs: a later start then says that this one does not
// answer, which is better than not starting at all.
func (i *instance) listen(dir string) error {
	_ = os.Remove(i.address) // left by a process that was killed
	sock := filepath.Join(dir, "instance.sock")
	if len(sock) > maxSocketPath { // in a folder of our own, which no other user can put anything in
		private, err := os.MkdirTemp("", "mxklab-")
		if err != nil {
			return err
		}
		i.private = private
		sock = filepath.Join(private, "instance.sock")
	}
	_ = os.Remove(sock) // the lock is ours, so nobody is listening on it
	l, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	i.listener = l
	if err := os.WriteFile(i.address, []byte(sock), 0o600); err != nil {
		return err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return // closed
			}
			go i.answer(c)
		}
	}()
	return nil
}

func (i *instance) answer(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	line, err := bufio.NewReader(io.LimitReader(c, int64(len(instanceAsk)))).ReadString('\n')
	if err != nil || line != instanceAsk {
		return
	}
	select {
	case i.show <- struct{}{}:
	default:
	}
	_, _ = io.WriteString(c, instanceAnswer)
}

func askToShow(address string) bool {
	sock, err := os.ReadFile(address)
	if err != nil {
		return false
	}
	c, err := net.DialTimeout("unix", string(sock), time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(c, instanceAsk); err != nil {
		return false
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	return err == nil && line == instanceAnswer
}

// stopAnswering is for when the window is going: a start from then on waits for this process to end and takes over,
// rather than ask for a window there is none of.
func (i *instance) stopAnswering() {
	i.stop.Do(func() {
		_ = os.Remove(i.address)
		if i.listener != nil {
			_ = i.listener.Close() // removes the socket too
		}
		if i.private != "" {
			_ = os.RemoveAll(i.private)
		}
	})
}

// Close gives the folder up.
func (i *instance) Close() {
	i.stopAnswering()
	_ = i.lock.Close()
}
