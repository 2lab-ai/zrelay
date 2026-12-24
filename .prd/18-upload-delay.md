Status: in-progress

# Uploads do not hold up everything else

## User requests verbatim

> 가만히 두면 이렇게 됨

> ㅚ적화하고 픽스해줘

> 아니 이걸 왜 맥에서 제한하는데 병신아 이게 맞아? 충분히 리서치해줘

The screen with the first two: **Connected** above **Timed out**, a selected device between 101 and 523 ms with two timeouts in ten checks, the phone at 130 ms, Google at 932 ms, 2.1 MB/s of upload.

## Cause

- The phone takes data over Wi-Fi faster than the mobile network carries it away. The rest waits in the phone in one line for all apps. Background uploads are enough to fill it.
- An ICMP Echo and the first packet of a TCP connection pass that line, so neither shows it. Ordinary data does: UDP, TCP data and DNS wait equally long.
- If a UDP flow waits too long, the phone ends the whole flow with everything in it. A VPN is one such flow.
- The Mac window calls a device that timed out **Connected**.

## Contract

### T57 · An upload fills the mobile network

The phone sets the pace, because the line is there and all uploads meet there: those of every laptop, over TCP and UDP, and those of phones that use the proxy. `UploadPace` belongs to one session of sharing.

1. It counts what goes to the mobile network. From 64 KB in one second on, it asks `1.1.1.1:53` over TCP for the start of authority of the DNS root, up to ten times a second. The time between two questions is random, 100 to 150 ms: in step with the pieces of a slow upload every question would wait for one, and look like a line. It ends 5 seconds after the upload. The phone sends the questions itself, so the Wi-Fi is not part of the answer time. Their connection uses the same network as the uploads and is opened at most once a second.
2. A line exists if the shortest of the last six answers is at least 60 ms above the shortest of the last minute. One late answer is the radio. If the connection for the questions opened at least 60 ms faster than the shortest answer, that time is the normal round trip instead: that first packet passes the line, so the normal round trip is known even if uploads filled the network before the watch began. The connection is new every 45 seconds.
3. With a line, the speed goes to half of what the network carried away in the last second, for a moment only, and back to all of it as soon as the line is gone. Without a line it grows in small steps, and faster the longer none forms.
   - If the line stays, the way itself may have got longer, for example with another cell. The kernel knows how much of each TCP upload the other end confirmed, and whether some of it did not even leave ([UploadReceipt](../app/src/main/java/ai/twolab/relay/UploadReceipt.java), `TCP_INFO`). For 1.5 seconds the phone compares what arrived with what left one round trip earlier:
     - All of it arrived → the longer round trip is the new normal, and the speed comes back. At that speed everything has to arrive for one more second. Otherwise it was a line, and what arrived is the speed of the network.
     - More arrived → the phone still sends what it had stored. Less arrived, or uploads have something to send that does not leave although the pace would let it → the network got slower. Both times what arrived is its speed.
     - Round trips differ too much to tell → it waits, up to 30 seconds.
   - Nobody confirms UDP, but the phone has no old datagrams. So the speed goes down to 42 percent every 0.8 seconds or later. If the line does not even get shorter at 80 KB per second, it is none.
   - Without either, the speed goes down to 70 percent every 1.5 seconds or later, and a line that stays for 30 seconds is the new normal.
   - Without receipts nobody knows the speed of the network. So the speed grows again from the one at which the line went away.
   - A pause of the uploads or of the radio does not count. The comparison starts again after it.
   - At most 256 uploads are followed, only while the phone watches, and as long as they send or have old data. The phone lets go of a connection before it ends.
4. All uploads share one clock. The first 16 KB of a stream do not wait for it, nor the first 16 KB of a proxy connection after a quiet second. After that the streams of a laptop take turns of 16 KB. What passed the clock counts, up to one second.
5. A datagram waits 60 ms on the phone at most, or 200 ms without a limit. At least one stays. A UDP flow with a connection of its own takes the same turns, and loses what comes before its turn. 16 KB in a second never wait.
6. Credit leaves the phone at once. The laptop may wait for it, and then nothing else happens on the connection.
7. No answer for 400 ms means that the radio stopped. Answers that come together afterwards say nothing about the speed, so nothing is concluded from the next 1.4 seconds.
8. Errors: no connection for the questions within 3 seconds, or no first answer within 10 seconds → no limit, and the next watch after a minute, later up to 16 minutes. No further answer for 10 seconds → no limit, and a new watch. If a longer round trip became the new normal although a connection opened fast, then for 5 minutes, later up to an hour, the time to open a connection does not count, because somebody nearer than the server may open it. The limit is never below 80 KB per second, which is enough to keep watching.
9. Uploads never use the kernel pipe of [bulk transfer](07-kernel-relay.md). It moves an unknown number of bytes at once.

Connect has no limit of its own. An app without this pace, on the phone, has none either: both have to be up to date.

### T58 · The phone cannot send a datagram

The phone keeps 256 datagrams per flow and gives up the oldest one. The flow and its source port stay. The kernel stores at most 128 KB of a TCP upload that it has not sent. The app stores what the laptop has [credit](19-speed.md) for, at most 64 MB for all laptops. Pieces up to 4 KB share a buffer, so an app with many small writes does not lose its connection.

### T59 · The Mac window

- A timeout is never below **Connected**. One timeout, a late reply or late replies in half of the history are **Slow**.
- If both test sites take 500 ms or more while the phone answers fast, the Internet is the slow place. The sentence says what can help and claims no cause.

## Contract tests

| ID | RED on the previous source | Checks |
|---|---|---|
| D1 | no pace on the phone | `UploadPaceTest`, an emulated mobile network with 12 seeds for each case: 4, 20 and 60 Mbit/s with 1, 4 and 8 uploads. Half of the small messages take less than 90 ms, 90 percent less than 160 ms, and uploads use 85 percent |
| D2 | same | the network changes its speed, stops now and then, stops for 0.7 to 8 seconds, or gets slow for another reason; uploads that run already, with up to 1 MB in line; a network that opens connections itself; a satellite; 1.5 Mbit/s with 40 uploads; an upload of the phone itself, which does not hold back |
| D3 | same | no answers, a server that goes away, and no question for a laptop that uploads little |
| D4 | a small message next to uploads takes over 400 ms | `TestJavaPace`: Connect, the phone code and real sockets with a mobile network of 20 Mbit/s behind them. TCP and UDP uploads, with and without the pace |
| D5 | 40 of 40 times up to 279 ms late | `MuxServerTest`: credit for data that waited for its turn, on a quiet connection |
| D6 | the flow ends and its newest datagrams get lost, a TCP connection with 256 small pieces ends | a phone that cannot send for a while |
| D7 | 35 to 45 seconds with 1 to 3 percent of the network | `UploadPaceTest`: 6 seconds after the way got 70 or 270 ms longer, and 10 seconds for UDP, for TCP next to UDP, for 1000 ms and with one slow server. Uploads that pause, or that have little to send, while it is not certain yet. A phone without receipts. `receipt_test.c`: the value of the kernel with a reader that stops. `MuxServerTest`: a connection that is followed ends at once, and its receipt is closed |
| D9 | a line of more than 400 ms that stays | `UploadPaceTest`: 10, 20 and 50 Mbit/s that become 1.5 to 25, with 1 to 8 uploads over TCP, UDP or both. None of it may look like a longer way |
| D8 | **Connected** above **Timed out** | the history of the screen above |

## Verification boundary

The mobile network in the tests is emulated.

If the round trip gets at least 60 ms longer without a line, uploads slow down until it is certain. From 30 ms to 100, 300 or 600 ms, over 100 runs each, they used 70 percent of the network again within 3.5 seconds over TCP, within 10 seconds with UDP, and within 34 seconds without receipts. Downloads and small messages are not affected.

If the network gets slower at once, a line exists until it is empty again. From 20 to 2 Mbit/s small messages were fast again after 11 seconds over TCP, at most 12, and with TCP and UDP together after 8 seconds, at most 17.

Not shown: the pace on a real phone and carrier, whether a new connection passes the line there, how much of a real network the uploads get over minutes, and the radio while the screen is off. An upload that is not limited always wins: next to one of the phone itself the laptop gets about a third of the network. Interruptions of the radio stay.
