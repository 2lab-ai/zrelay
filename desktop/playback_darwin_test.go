package main

import (
    "testing"
    "os"
    "time"
    "strconv"
    "io"
)

func TestBrowserPlayback(t *testing.T) {
    port, err := strconv.Atoi(os.Getenv("PROXY_PORT"))
    if err != nil { t.Fatal(err) }
    var profile string
    window,err:=launchBrowser(browserPaths(),"192.168.49.1",port,func(dir,host,address string) []string {
        profile=dir
        args:=streamArgs(dir,host,"127.0.0.1:"+strconv.Itoa(port))
        args[len(args)-1]="http://media.invalid/"
        return append([]string{"--headless=new"},args...)
    })
    if err!=nil {t.Fatal(err)}
    io.Copy(io.Discard,os.Stdin)
    if err:=window.close(); err!=nil { t.Fatal(err) }
    time.Sleep(800*time.Millisecond)
    if _,err:=os.Stat(profile); !os.IsNotExist(err) { t.Fatal("temporary profile left on disk") }
    t.Log("Confirmed browser process exit and temporary profile cleanup")
}
