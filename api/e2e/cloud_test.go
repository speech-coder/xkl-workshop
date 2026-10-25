package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	objKey = "corpora/c1/clip.annot.json"
	wavKey = "corpora/c1/clip.wav"
)

func annot(notes string) string {
	return fmt.Sprintf(`{"schema":"xkl.annotation/1","id":"0190a1c2-5b3e-7000-8000-000000000001",
"recording":{"name":"clip","sample_rate":16000,"total_samples":0},"notes":%q,"tiers":[]}`, notes)
}

// wav is n bytes that begin like a RIFF/WAVE file, then a pattern.
func wav(n int) []byte {
	b := make([]byte, n)
	copy(b, "RIFF\x00\x00\x00\x00WAVE")
	for i := 12; i < n; i++ {
		b[i] = byte(i * 13)
	}
	return b
}

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, b)
	}
	return m
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func hasAll(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%s does not contain %q:\n%s", what, p, text)
		}
	}
}

func hasNone(t *testing.T, what, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if p != "" && strings.Contains(text, p) {
			t.Errorf("%s contains %q:\n%s", what, p, text)
		}
	}
}

func put(srv *server, key, body string, kv ...string) reply {
	srv.t.Helper()
	return srv.do("PUT", "/api/store/objects/"+key, strings.NewReader(body), append([]string{"Content-Type", "application/json"}, kv...)...)
}

// --- cloud mode -------------------------------------------------------------------------------------

func TestCloudObjectsAreVersionedAndLandUnderTheUsersTree(t *testing.T) {
	for _, b := range backends(t) {
		t.Run(b.name, func(t *testing.T) {
			dir, port := workdir(t), freePort(t)
			srv := start(t, dir, cloudConfig(b, dir, port, "", ""), port, b.env())

			// Create, read, update, and a stale update is refused.
			r := want(t, put(srv, objKey, annot("one"), "If-None-Match", "*"), 201)
			if decode(t, r.body)["rev"] != float64(1) {
				t.Errorf("%s", r)
			}
			head := want(t, srv.do("GET", "/api/store/objects/"+objKey, nil), 200)
			hasAll(t, "the document", string(head.body), `"one"`)
			want(t, put(srv, objKey, annot("two"), "If-Match", `"1"`), 200)
			want(t, put(srv, objKey, annot("stale"), "If-Match", `"1"`), 409)
			want(t, put(srv, objKey, annot("nobase")), 428)
			if rev := decode(t, want(t, srv.do("GET", "/api/store/history/"+objKey, nil), 200).body)["revisions"].([]any); len(rev) != 2 {
				t.Errorf("history: %d revisions", len(rev))
			}
			l := decode(t, want(t, srv.do("GET", "/api/store/list?prefix=corpora", nil), 200).body)["objects"].([]any)
			if len(l) != 1 || l[0].(map[string]any)["key"] != objKey {
				t.Errorf("list: %v", l)
			}

			// In the bucket: the head and its history under users/<id>/, and nothing
			// anywhere else.
			root := "users/" + b.user + "/"
			var heads, hist int
			for _, k := range b.keys(t, "users/"+b.user) {
				if !strings.HasPrefix(k, root) {
					t.Errorf("a key outside the user's tree: %s", k)
				}
				switch {
				case k == root+objKey:
					heads++
				case strings.Contains(k, "/.xkl/history/"): // beside each corpus: corpora/c1/.xkl/history/<name>/<rev>.json
					hist++
				}
			}
			if heads != 1 || hist != 2 {
				t.Errorf("head %d, history entries %d: %v", heads, hist, b.keys(t, "users/"+b.user))
			}
			if b.fake != nil {
				for _, k := range b.fake.Keys() {
					if !strings.HasPrefix(k, root) {
						t.Errorf("the bucket holds %s", k)
					}
				}
			}
			// What the API served is exactly what is stored.
			rc, _, err := b.raw.Get(context.Background(), root+objKey)
			if err != nil {
				t.Fatal(err)
			}
			stored := new(bytes.Buffer)
			_, _ = stored.ReadFrom(rc)
			rc.Close()
			served := want(t, srv.do("GET", "/api/store/objects/"+objKey, nil), 200)
			if !bytes.Equal(stored.Bytes(), served.body) || !strings.Contains(stored.String(), `"two"`) {
				t.Errorf("stored %q\nserved %q", stored.Bytes(), served.body)
			}

			// Deleting is soft: the object goes, its history stays.
			want(t, srv.do("DELETE", "/api/store/objects/"+objKey, nil, "If-Match", `"2"`), 200)
			want(t, srv.do("GET", "/api/store/objects/"+objKey, nil), 404)

			srv.stop()
			log := srv.out.String()
			hasAll(t, "the log", log, "store=s3", "within=users/", "bucket="+b.bucket, "auth=verify", "issuer=tiny-auth-ws", "keys=k1")
			hasNone(t, "the log", log, b.access, b.secret, "fixed user")
		})
	}
}

func TestCloudRecordingsAreStreamedInPartsAndReadByRange(t *testing.T) {
	for _, b := range backends(t) {
		t.Run(b.name, func(t *testing.T) {
			dir, port := workdir(t), freePort(t)
			// 5 MiB is the smallest part S3 takes, so a 6 MiB recording is two.
			srv := start(t, dir, cloudConfig(b, dir, port, "", "    part_size: 5242880\n"), port, b.env())
			path := "/api/store/blobs/"
			root := "users/" + b.user + "/"

			small := wav(3000)
			want(t, srv.do("PUT", path+wavKey, bytes.NewReader(small), "Content-Type", "audio/wav", "If-None-Match", "*"), 201)
			want(t, srv.do("PUT", path+wavKey, bytes.NewReader(small), "Content-Type", "audio/wav", "If-None-Match", "*"), 412)
			if got := want(t, srv.do("GET", path+wavKey, nil), 200).body; !bytes.Equal(got, small) {
				t.Errorf("a recording came back different (%d bytes)", len(got))
			}
			if got := want(t, srv.do("GET", path+wavKey, nil, "Range", "bytes=100-199"), 206).body; !bytes.Equal(got, small[100:200]) {
				t.Errorf("a range came back different")
			}
			// Not a recording: refused before anything is written.
			want(t, srv.do("PUT", path+"corpora/c1/fake.wav", strings.NewReader("this is a web page"), "Content-Type", "audio/wav", "If-None-Match", "*"), 415)

			big := wav(6<<20 + 123)
			want(t, srv.do("PUT", path+"corpora/c1/big.wav", bytes.NewReader(big), "Content-Type", "audio/wav", "If-None-Match", "*"), 201)
			got := want(t, srv.do("GET", path+"corpora/c1/big.wav", nil), 200).body
			if len(got) != len(big) || sum(got) != sum(big) {
				t.Fatalf("a 6 MiB recording came back different: %d bytes", len(got))
			}
			// A range across the boundary between the two parts.
			edge := 5 << 20
			if r := want(t, srv.do("GET", path+"corpora/c1/big.wav", nil, "Range", fmt.Sprintf("bytes=%d-%d", edge-10, edge+10)), 206).body; !bytes.Equal(r, big[edge-10:edge+11]) {
				t.Errorf("a range across two parts came back different")
			}
			if r := want(t, srv.do("GET", path+"corpora/c1/big.wav", nil, "Range", fmt.Sprintf("bytes=%d-", len(big)-5)), 206).body; !bytes.Equal(r, big[len(big)-5:]) {
				t.Errorf("the tail came back different")
			}

			// In the bucket: whole, under the user's tree, and made by a multipart
			// upload where the fake can say so.
			in, err := b.raw.Stat(context.Background(), root+"corpora/c1/big.wav")
			if err != nil || in.Size != int64(len(big)) {
				t.Errorf("%+v %v", in, err)
			}
			if _, err := b.raw.Stat(context.Background(), root+"corpora/c1/fake.wav"); err == nil {
				t.Error("a refused upload was stored")
			}
			if b.fake != nil {
				if b.fake.Completed() != 1 || len(b.fake.PartSizes()) != 2 || b.fake.PartSizes()[0] != 5<<20 || b.fake.Aborted() != 0 || b.fake.OpenUploads() != 0 {
					t.Errorf("completed %d, parts %v, aborted %d, open %d", b.fake.Completed(), b.fake.PartSizes(), b.fake.Aborted(), b.fake.OpenUploads())
				}
			}
			// Deleting a recording is hard.
			want(t, srv.do("DELETE", path+"corpora/c1/big.wav", nil), 204)
			want(t, srv.do("GET", path+"corpora/c1/big.wav", nil), 404)
			if _, err := b.raw.Stat(context.Background(), root+"corpora/c1/big.wav"); err == nil {
				t.Error("a deleted recording is still stored")
			}
			srv.stop()
		})
	}
}

func TestCloudStateSurvivesARestartAndTheCatalogIsRebuiltFromTheBucket(t *testing.T) {
	for _, b := range backends(t) {
		t.Run(b.name, func(t *testing.T) {
			dir, port := workdir(t), freePort(t)
			cfg := cloudConfig(b, dir, port, "", "")
			srv := start(t, dir, cfg, port, b.env())
			want(t, put(srv, objKey, annot("kept"), "If-None-Match", "*"), 201)
			want(t, srv.do("PUT", "/api/store/blobs/"+wavKey, bytes.NewReader(wav(2000)), "Content-Type", "audio/wav", "If-None-Match", "*"), 201)
			epoch := decode(t, want(t, srv.do("GET", "/api/store/changes", nil), 200).body)["epoch"]
			before := want(t, srv.do("GET", "/api/store/objects/"+objKey, nil), 200).body
			srv.stop()

			// The same catalog file: the same epoch, the same documents.
			srv = start(t, dir, cfg, port, b.env())
			if got := decode(t, want(t, srv.do("GET", "/api/store/changes", nil), 200).body)["epoch"]; got != epoch {
				t.Errorf("the epoch changed across a restart: %v -> %v", epoch, got)
			}
			if got := want(t, srv.do("GET", "/api/store/objects/"+objKey, nil), 200).body; !bytes.Equal(got, before) {
				t.Error("the document changed across a restart")
			}
			want(t, put(srv, objKey, annot("second"), "If-Match", `"1"`), 200)
			srv.stop()

			// The catalog file lost: it is rebuilt from what is in the bucket.
			if err := os.Remove(filepath.Join(dir, "catalog.db")); err != nil {
				t.Fatal(err)
			}
			srv = start(t, dir, cfg, port, b.env())
			defer srv.stop()
			if got := decode(t, want(t, srv.do("GET", "/api/store/changes", nil), 200).body)["epoch"]; got == epoch {
				t.Error("a rebuilt catalog kept the old epoch, so a consumer would not know to start over")
			}
			l := decode(t, want(t, srv.do("GET", "/api/store/list", nil), 200).body)["objects"].([]any)
			var seen []string
			for _, o := range l {
				seen = append(seen, o.(map[string]any)["key"].(string))
			}
			if len(seen) != 2 {
				t.Errorf("the rebuilt list: %v", seen)
			}
			if !strings.Contains(string(want(t, srv.do("GET", "/api/store/objects/"+objKey, nil), 200).body), `"second"`) {
				t.Error("the latest revision was not served after a rebuild")
			}
			hasAll(t, "the log", srv.out.String(), "catalog reconciled")
		})
	}
}

func TestCloudLeavesTheOperatorsObjectsAndOtherUsersAlone(t *testing.T) {
	for _, b := range backends(t) {
		t.Run(b.name, func(t *testing.T) {
			ctx := context.Background()
			var r [4]byte
			_, _ = rand.Read(r[:])
			op := "e2e-operator-" + hex.EncodeToString(r[:])
			other := "users/other" + hex.EncodeToString(r[:])
			seeds := map[string][]byte{op + "/SPEAKER_1/a.wav": wav(4000), op + "/notes.txt": []byte("the operator's"), other + "/corpora/z.wav": wav(2500)}
			for k, v := range seeds {
				if _, err := b.raw.Put(ctx, k, bytes.NewReader(v)); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() {
				for k := range seeds {
					_ = b.raw.Delete(ctx, k)
				}
			})

			if b.fake != nil {
				b.fake.ResetLog() // from here on, only what the server does
			}
			dir, port := workdir(t), freePort(t)
			srv := start(t, dir, cloudConfig(b, dir, port, "", ""), port, b.env())
			defer srv.stop()

			// Nothing of the operator's or the other user's is the user's.
			if l := decode(t, want(t, srv.do("GET", "/api/store/list", nil), 200).body)["objects"].([]any); len(l) != 0 {
				t.Errorf("the user sees %v", l)
			}
			if n := decode(t, want(t, srv.do("GET", "/api/store/usage", nil), 200).body)["bytes"]; n != float64(0) {
				t.Errorf("the user is charged for what is not theirs: %v bytes", n)
			}
			for _, p := range []string{
				"/api/store/blobs/" + op + "/SPEAKER_1/a.wav",
				"/api/store/blobs/../../" + op + "/SPEAKER_1/a.wav",
				"/api/store/blobs/..%2f..%2f" + op + "/SPEAKER_1/a.wav",
				"/api/store/objects/" + op + "/notes.txt",
				"/api/store/blobs/../" + other + "/corpora/z.wav",
				"/api/store/blobs/..%2f" + other + "/corpora/z.wav",
			} {
				if got := srv.do("GET", p, nil); got.status == 200 || bytes.Contains(got.body, []byte("operator's")) {
					t.Errorf("GET %s: %s", p, got)
				}
			}
			// A write cannot reach them either.
			if r := srv.do("PUT", "/api/store/blobs/../"+op+"/SPEAKER_1/a.wav", bytes.NewReader(wav(100)), "Content-Type", "audio/wav", "If-None-Match", "*"); r.status < 400 {
				t.Errorf("a write outside the user's tree: %s", r)
			}
			if r := srv.do("DELETE", "/api/store/blobs/"+op+"/SPEAKER_1/a.wav", nil); r.status != 404 {
				t.Errorf("DELETE of the operator's recording: %s", r)
			}
			// The user's own work is unaffected, and next to theirs the rest is as it was.
			want(t, put(srv, objKey, annot("mine"), "If-None-Match", "*"), 201)
			var asked []string
			if b.fake != nil {
				asked = b.fake.Log() // before this test's own looking
			}
			for k, v := range seeds {
				rc, _, err := b.raw.Get(ctx, k)
				if err != nil {
					t.Errorf("%s: %v", k, err)
					continue
				}
				got := new(bytes.Buffer)
				_, _ = got.ReadFrom(rc)
				rc.Close()
				if !bytes.Equal(got.Bytes(), v) {
					t.Errorf("%s was changed", k)
				}
			}
			// The server never even asked about them: its start-up scan, and everything
			// else it did, stayed inside users/. Every request is a call on the bucket
			// with a prefix under users/, or on a key under users/.
			for _, line := range asked {
				_, uri, _ := strings.Cut(line, " ")
				path, query, _ := strings.Cut(uri, "?")
				switch {
				case path == "/"+b.bucket && !strings.Contains(query, "prefix="):
					// a call on the bucket itself (HeadBucket)
				case path == "/"+b.bucket:
					q, _ := url.ParseQuery(query)
					// "users/", with the slash: "users" would also match usersish/... and so on.
					if !strings.HasPrefix(q.Get("prefix"), "users/") {
						t.Errorf("the server listed outside users/: %s", line)
					}
				case path == "/"+b.bucket+"/users" && strings.HasPrefix(line, "HEAD "):
					// the store's own check that no object is named "users", which would
					// clash with the whole tree below it (no key is a prefix of another)
				case !strings.HasPrefix(path, "/"+b.bucket+"/users/"):
					t.Errorf("the server asked the bucket about a key outside users/: %s", line)
				}
			}
			if len(asked) == 0 && b.fake != nil {
				t.Error("no requests were seen, so the check above proved nothing")
			}
		})
	}
}

func TestCloudRefusesAnOverQuotaWriteAndStoresNothingOfIt(t *testing.T) {
	b := fakeBackend(t)
	dir, port := workdir(t), freePort(t)
	srv := start(t, dir, cloudConfig(b, dir, port, "  quota_bytes: 6000\n", ""), port, b.env())
	defer srv.stop()
	want(t, put(srv, objKey, annot("fits"), "If-None-Match", "*"), 201)
	want(t, srv.do("PUT", "/api/store/blobs/"+wavKey, bytes.NewReader(wav(20000)), "Content-Type", "audio/wav", "If-None-Match", "*"), 507)
	if _, err := b.raw.Stat(context.Background(), "users/"+b.user+"/"+wavKey); err == nil {
		t.Error("a recording that did not fit was stored")
	}
	if b.fake.OpenUploads() != 0 {
		t.Errorf("%d uploads left open", b.fake.OpenUploads())
	}
	// And a deletion is never refused, so the user can always get back under.
	want(t, srv.do("DELETE", "/api/store/objects/"+objKey, nil, "If-Match", `"1"`), 200)
}

func TestCloudWithTheDesktopGuardOn(t *testing.T) {
	b := fakeBackend(t)
	dir, port := workdir(t), freePort(t)
	token := strings.Repeat("0123456789abcdef", 4)
	env := b.env()
	env["XKL_LAUNCH_TOKEN"] = token
	srv := start(t, dir, cloudConfig(b, dir, port, "", ""), port, env)
	defer srv.stop()
	want(t, srv.do("GET", "/api/health", nil), 200) // the launcher's way of learning it is up
	want(t, srv.do("GET", "/api/store/list", nil), 401)
	want(t, srv.do("GET", "/api/store/list", nil, "Authorization", "Bearer "+token), 200)
	want(t, srv.do("GET", "/api/store/list", nil, "Authorization", "Bearer "+strings.Repeat("f", 64)), 401)
	want(t, srv.do("GET", "/api/store/list", nil, "Authorization", "Bearer "+token, "Host", "evil.example"), 403)
	want(t, put(srv, objKey, annot("guarded"), "If-None-Match", "*", "Authorization", "Bearer "+token), 201)
	if _, err := b.raw.Stat(context.Background(), "users/"+b.user+"/"+objKey); err != nil {
		t.Error(err)
	}
}

// --- a server that cannot start is said so, and says why ---------------------------------------------

func TestCloudRefusesToStartAndSaysWhy(t *testing.T) {
	b := fakeBackend(t)
	tests := []struct {
		name   string
		config func(dir string, port int) string
		env    map[string]string
		expect []string // in the output
	}{
		{"no credentials", func(d string, p int) string { return cloudConfig(b, d, p, "", "") }, nil, []string{"XKL_S3_ACCESS_KEY"}},
		{"only half of them", func(d string, p int) string { return cloudConfig(b, d, p, "", "") },
			map[string]string{"XKL_S3_ACCESS_KEY": b.access}, []string{"XKL_S3_SECRET_KEY"}},
		{"a key the server does not know", func(d string, p int) string { return cloudConfig(b, d, p, "", "") },
			map[string]string{"XKL_S3_ACCESS_KEY": "AKWRONGKEY", "XKL_S3_SECRET_KEY": "wrong-secret-value"}, []string{"objects.s3", "access key or secret was refused"}},
		{"a bucket that is not there", func(d string, p int) string {
			bb := b
			bb.bucket = "no-such-bucket"
			return cloudConfig(bb, d, p, "", "")
		}, b.env(), []string{"objects.s3", "no such bucket"}},
		{"a credential in the file", func(d string, p int) string {
			return cloudConfig(b, d, p, "", "    secret_key: do-not-do-this\n")
		}, b.env(), []string{"XKL_S3_ACCESS_KEY", "configuration file"}},
		{"a folder and a bucket", func(d string, p int) string {
			return cloudConfig(b, d, p, "  root: "+filepath.Join(d, "r")+"\n", "")
		}, b.env(), []string{"alternatives"}},
		{"a part under 5 MiB", func(d string, p int) string { return cloudConfig(b, d, p, "", "    part_size: 1048576\n") }, b.env(), []string{"part_size"}},
		{"no catalog path", func(d string, p int) string {
			return strings.Replace(cloudConfig(b, d, p, "", ""), fmt.Sprintf("  catalog: %q\n", filepath.Join(d, "catalog.db")), "", 1)
		}, b.env(), []string{"objects.catalog"}},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			dir, port := workdir(t), freePort(t)
			code, out := fails(t, dir, c.config(dir, port), c.env)
			if code != 1 {
				t.Errorf("exit status %d, want 1:\n%s", code, out)
			}
			hasAll(t, "the output", out, c.expect...)
			hasNone(t, "the output", out, b.secret, "AKWRONGKEY", "wrong-secret-value", "do-not-do-this", b.endpoint)
			if strings.Contains(out, "xkl-workshop listening") {
				t.Errorf("it started:\n%s", out)
			}
		})
	}
}

func TestCloudRefusesToStartWhenTheStoreIsDown(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out the retries")
	}
	b := fakeBackend(t)
	b.fake.Close()
	dir, port := workdir(t), freePort(t)
	start := time.Now()
	code, out := fails(t, dir, cloudConfig(b, dir, port, "", ""), b.env())
	if code != 1 {
		t.Errorf("exit status %d, want 1:\n%s", code, out)
	}
	hasAll(t, "the output", out, "objects.s3", "cannot be used")
	hasNone(t, "the output", out, b.secret, b.access, b.endpoint)
	if d := time.Since(start); d > 60*time.Second {
		t.Errorf("took %v to give up", d)
	}
}

// --- the desktop is as it was --------------------------------------------------------------------------------

func TestDesktopObjectsAreFilesInTheFolderAndNotUnderUsers(t *testing.T) {
	dir, port := workdir(t), freePort(t)
	srv := start(t, dir, desktopConfig(dir, port), port, nil)
	want(t, put(srv, objKey, annot("on disk"), "If-None-Match", "*"), 201)
	want(t, srv.do("PUT", "/api/store/blobs/"+wavKey, bytes.NewReader(wav(2000)), "Content-Type", "audio/wav", "If-None-Match", "*"), 201)
	srv.stop()

	root := filepath.Join(dir, "mxklab")
	for _, f := range []string{objKey, wavKey} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s is not on disk: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "users")); err == nil {
		t.Error("the desktop's tree has a users/ folder")
	}
	if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(objKey))); err != nil || !strings.Contains(string(b), `"on disk"`) {
		t.Errorf("%v", err)
	}
	hasAll(t, "the log", srv.out.String(), "store=folder", "catalog reconciled")
	hasNone(t, "the log", srv.out.String(), "store=s3")
}
