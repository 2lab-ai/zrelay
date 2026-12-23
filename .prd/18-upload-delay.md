Status: in-progress

# Uploads do not hold up everything else

## User requests verbatim

> 가만히 두면 이렇게 됨

> ㅚ적화하고 픽스해줘

The screen with it: **Connected** above **Timed out**, a selected device between 101 and 523 ms with two timeouts in ten checks, the phone at 130 ms, Google at 932 ms, 2.1 MB/s of upload.

## Cause

- The phone takes data over Wi-Fi faster than the mobile network carries it away. The rest waits in the phone in one line for all apps. Background uploads are enough to fill it.
- An ICMP Echo and the first packet of a TCP connection pass that line, so neither shows it. Ordinary data does: UDP, TCP data and DNS wait equally long.
- If a UDP flow waits too long, the phone ends the whole flow with everything in it. A VPN is one such flow.
- The Mac window calls a device that timed out **Connected**.

## Contract

### T57 · An upload fills the mobile network

1. `muxWriter.step` counts what leaves. From 64 KB in one second on, one `watchUpload` runs per tunnel. It asks `1.1.1.1:53` over TCP for the start of authority of the DNS root, about eight times a second. The time between two questions is random, 100 to 150 ms: in step with the pieces of a slow upload every question would wait for one, and look like a line. It ends 5 seconds after the upload. The questions go out with the control frames, so they never wait on the laptop. Their connection is opened at most once a second.
2. A line exists if the shortest of the last six round trips is at least 60 ms above the shortest of the last minute. One late answer is the radio. If the connection for the questions opened at least 60 ms faster than the shortest answer, that time is the normal round trip instead: a phone sends that first packet ahead of the line, so the normal round trip is known even if uploads filled the phone before the watch began. The connection is new every 45 seconds.
3. With a line, the speed goes to half of the highest speed that formed no line, for a moment only, and back to it as soon as the line is gone. The next cut needs an answer since the last one. Without a line it grows in small steps.
4. All carriers share one clock. Control frames and the first turn of a stream do not wait for it. All other data does. What passed it counts, up to one second.
5. A datagram waits 60 ms on the laptop at most, or 200 ms without a limit. At least one packet stays.
6. Errors: no connection for the questions within 3 seconds, or no first answer within 10 seconds → no limit, and the next watch after a minute, later up to 16 minutes. The longer time is for a phone with several seconds of data in line. No further answer for 10 seconds → no limit, and a new watch. A line that stays for 30 seconds → its round trip is the new normal, because the reason is somewhere else. For 5 minutes, later up to an hour, the time to open a connection does not count then, because somebody nearer than the server may open it. The speed never goes below 80 KB per second, which is enough to start a watch.

### T58 · The phone cannot send a datagram

The phone keeps 256 datagrams per flow and gives up the oldest one. The flow and its source port stay. A TCP upload stores at most 128 KB that the phone has not sent, in up to 4096 pieces.

### T59 · The Mac window

- A timeout is never below **Connected**. One timeout, a late reply or late replies in half of the history are **Slow**.
- If both test sites take 500 ms or more while the phone answers fast, the Internet is the slow place. The sentence says what can help and claims no cause.

## Contract tests

| ID | RED on the previous source | Checks |
|---|---|---|
| D1 | a small flow takes 430 ms next to uploads | 4, 20 and 60 Mbit/s with 1, 4 and 8 uploads: half of the round trips below 90 ms, 90 percent below 160 ms, uploads use 85 percent |
| D2 | same, and 430 ms for good if the uploads ran before the watch | the network changes its speed, stops now and then, or gets slow for another reason; uploads that run already, with up to 4 seconds of data in line; a network that opens connections itself, 15 to 145 ms before the server answers; an upload of the phone itself, which does not hold back |
| D3 | same | inside a VPN, with and without uploads next to it |
| D4 | uploads crawl at 5 percent if the questions wait on the laptop, 70 new connections after a break | no answers, a break of seconds, a server that hangs up, 1.5 Mbit/s with 40 uploads, short bursts, and nothing extra for a laptop that uploads little |
| D5 | the flow ends and its newest datagrams get lost, a TCP connection with 256 small pieces ends | a phone that cannot send for a while |
| D6 | **Connected** above **Timed out** | the history of the screen above |

## Verification boundary

The mobile network in the tests is emulated. The engine also ran against a real phone and carrier, with its own three uploads next to the traffic of the laptop: another UDP flow took 279 ms without the limit and 102 ms with it, 90 percent within 368 and 237 ms, three times 10 seconds each. The other uploads of the laptop were not limited in that run, so they took the room that the limit left. An upload that is not limited always wins: next to one of the phone itself the laptop gets about a third of the network, and less in some minutes. Not shown: other carriers, how much of a real network the uploads get over minutes, a large download next to the uploads, the changed phone app, and the radio while the screen is off. Interruptions of the radio stay.
