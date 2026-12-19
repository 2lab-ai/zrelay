import http.server as h,subprocess as sp,threading,tempfile,base64,os,pathlib,shutil
data=base64.b64decode(open('tests/fixture.b64','rb').read())
page=b"""<html><body><video autoplay muted playsinline id="player"></video><script>
const video = document.querySelector('video'), ms = new MediaSource();
video.src = URL.createObjectURL(ms);
const report = s=>fetch('/result/'+s);
video.onerror=()=>report('error'+video.error.code);
video.onended=()=>report('ended-'+video.currentTime+'-'+video.getVideoPlaybackQuality().totalVideoFrames);
ms.onsourceopen=async()=>{
try {
const buf = ms.addSourceBuffer('video/mp4; codecs="avc1.42C00A"');
for(let i=0;i<5;i++){
  let r=await fetch('/segment/'+i);
  if(!r.ok)throw Error('fetch');
  let chunk=await r.arrayBuffer();
  await new Promise((ok,fail)=>{buf.onupdateend=ok;buf.onerror=fail;buf.appendBuffer(chunk)});
  if(i==1)video.play().catch(()=>report('play-error'));
}
ms.endOfStream();
}catch(e){report('MSE-error')}
}
</script></body></html>"""
result=threading.Event()
parts=[0,772,3218,5062,6864,len(data)]
seen=[]
status=''
class Site(h.BaseHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_GET(self):
        global status
        mime='text/html'
        if self.path=='/':content=page
        elif self.path.startswith('/segment/'):
            n=int(self.path[9:])
            seen.append(n)
            content=data[parts[n]:parts[n+1]]
            mime='video/mp4'
        elif self.path.startswith('/result/'):
            status=self.path[8:]
            result.set()
            content=b'ok'
        else: self.send_error(404);return
        self.send_response(200)
        self.send_header('Content-Type',mime)
        self.send_header('Content-Length',str(len(content)))
        self.end_headers()
        self.wfile.write(content)
site=h.ThreadingHTTPServer(('127.0.0.1',0),Site)
threading.Thread(target=site.serve_forever,daemon=True).start()
with tempfile.TemporaryDirectory() as folder, sp.Popen(['java','-cp',os.environ['RUNNER_TEMP'],'ai.twolab.relay.PlaybackPhone',str(site.server_port)],stdin=sp.PIPE,stdout=sp.PIPE) as phone:
    try:
        port=int(phone.stdout.readline())
        proxy='http://127.0.0.1:'+str(port)
        r=sp.run(['curl','-q','--max-time','10','-so','/dev/null','-w','CONNECT %{http_connect}, HTTP %{http_code}, certificate verification %{ssl_verify_result}','--noproxy','','--proxy',proxy,'https://chzzk.naver.com/'],capture_output=True,text=True)
        print('Public CHZZK home through LocalProxy',r.returncode,r.stdout,flush=True)
        chrome='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
        print(sp.check_output([chrome,'--version']).decode(),flush=True)
        child=sp.Popen([chrome,'--headless=new','--user-data-dir='+folder,'--no-first-run','--no-default-browser-check','--proxy-server='+proxy,'--proxy-bypass-list=127.0.0.1','--disable-background-mode','--disable-quic','--new-window','http://media.invalid/'],stdout=sp.DEVNULL,stderr=sp.DEVNULL)
        try:
            result.wait(20)
            print('MediaSource segments through LocalProxy',seen,'playback',status,'browser exit',child.poll(),flush=True)
            assert seen==[0,1,2,3,4] and status.startswith('ended-') and float(status.split('-')[1])>=3.9 and int(status.split('-')[2])>=55
        finally:
            child.terminate()
            child.wait(timeout=5)
    finally:phone.stdin.close()
