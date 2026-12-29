"""Small requests on one open connection before, during and after an upload of 4 MB.

Run it on a laptop that is connected through the phone. It uses about 4 MB.
"""
import http.client
import os
import statistics
import subprocess
import tempfile
import time

UPLOAD = 'https://speed.cloudflare.com/__up'
link = http.client.HTTPSConnection('www.google.com', timeout=15)


def ask():
    start = time.monotonic()
    link.request('GET', '/generate_204')
    link.getresponse().read()
    return (time.monotonic() - start) * 1000


def show(when, times):
    print(f'{when}: {len(times)} requests, middle {statistics.median(times):.0f} ms, most {max(times):.0f} ms' if times else f'{when}: none')


def several(n):
    times = []
    for _ in range(n):
        times.append(ask())
        time.sleep(.1)
    return times


ask()
show('before', several(20))
with tempfile.NamedTemporaryFile() as data:
    data.write(os.urandom(4_000_000))
    data.flush()
    upload = subprocess.Popen(['curl', '-s', '-m', '60', '-o', os.devnull, '-w', '%{http_code} %{speed_upload} %{time_total}',
                               '--data-binary', '@' + data.name, '-H', 'Content-Type: application/octet-stream', UPLOAD],
                              stdout=subprocess.PIPE, text=True)
    time.sleep(.5)
    during = []
    while upload.poll() is None:
        during.append(ask())
        time.sleep(.05)
    code, speed, took = upload.stdout.read().split()
print(f'upload: HTTP {code}, {float(speed) / 1e6:.2f} MB/s, {float(took):.1f} s')
show('during', during)
time.sleep(2)
show('after', several(15))
