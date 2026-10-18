package main

// appID names the window to the desktop (the GTK application id, which GTK also takes as the Wayland app id and the
// X window class). The task bar finds the app's icon by it: packaging/org.wails.mxklab.desktop is named for it, and
// install-desktop.sh puts that file and the icon where the desktop looks. It is set here rather than left to Wails'
// derived default so that it cannot change with the library, and a test holds the .desktop file to it.
const appID = "org.wails.mxklab"
