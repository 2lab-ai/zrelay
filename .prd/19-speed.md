Status: in-progress

What is left and how to measure it: [speed/loop.md](speed/loop.md)

# As fast as the way allows, and never slow for good

## User requests verbatim

> 1. 아무튼 지금 최적화해서 절대로 느려지지 않게 만들어줘

> 2. asm으로 병목부분을 최적화해서 쓰든 최대한 빠르게 10배 빨라지게 만들어줘

## Cause

A stream in the shared Wi-Fi connections may send 64 KB before the other side confirms it. So its speed is 64 KB per round trip between laptop and phone, whatever the networks can do:

| Round trip | One stream at most |
|---|---|
| 4 ms | 15 MB/s |
| 30 ms | 2.2 MB/s |
| 130 ms, a phone that saves power | 0.5 MB/s |

Copying is not the limit. A megabyte takes 1 to 3 ms on each side of the test host, so assembly for the copy loop would change nothing here. Kernel pipes with an ARM64 loop stay for downloads of phones that use the proxy.

Once a stream may send enough, the way between the kernel of the laptop and Connect is the limit. A megabyte is about 770 packets. macOS keeps one packet for the reader of a virtual adapter, and the next one leaves only after a read (`utun_max_pending_packets` in `bsd/net/if_utun.c` of XNU). Four uploads at once were no faster than with 64 KB of credit. Connect also wrote each packet to the laptop alone.

A larger fixed window is no solution. On a slow Wi-Fi it only makes the line longer that every small message waits in: 23 ms became 793 ms.

A download can also stand still for good. Connect hands packets to the laptop through a queue of 512, and what does not fit is dropped. One connection may have several thousand packets on the way, so a laptop that is busy for a moment is enough. The TCP stack in Connect then replaces about two lost packets per timeout. With 32 downloads at once, up to 7 stood still, and up to 16 once each had more than 64 KB on the way.

## Contract

### T60 · The credit of a stream follows its speed

1. A stream may have its speed x (2 x the round trip + 20 ms) on the way. Twice the round trip lets it double its speed with every round trip until something else limits it. The 20 ms carry it over a Wi-Fi that falters. Together they bound the line.
2. The speed is the best one of the last 2 to 4 seconds, measured over at least 40 ms and one round trip. One slow moment does not count. After 10 seconds without data a stream starts from 64 KB again.
3. Both sides measure the round trip while data arrives, one question at a time. Questions and answers are frames without data. The round trip is the usual one of the last five.
4. If an answer takes longer than the formula allows, there is either a line or a longer way. A trial takes most of the credit away for a few answers. If they come sooner and the data as fast as before, it was a line: the trial goes on with half as much until the answers do not come sooner any more, and the older speeds are void. Otherwise the way itself got longer, and the new round trip counts. The first round trip gets a trial after a second, a later one without proof after 10.
5. Only after a line, for 30 seconds, a stream starts from 16 KB instead of 64, and gets its speed x (1.25 x the round trip + 10 ms).
6. Limits: 4 MB for a download and 2 MB for an upload. All streams of a Wi-Fi connection together get 32 and 8 MB beyond 64 KB each, and a single one at most a quarter of what is left. A stream at rest keeps its credit, so a new one still finds some.
7. A lost Wi-Fi connection takes its question along. After the last one, the round trip starts over.

### T61 · Older versions

The phone offers `X-ZRelay-Window: 1` together with multiplexing. Connect answers with a frame of type 10 (stream 1, no data). Only then do both sides accept more than 64 KB, and frames of type 11 (question) and 12 (answer) with the number of the question as the stream. Every other combination of versions keeps 64 KB. More credit than agreed ends the connection.

### T62 · A lost packet does not stop a connection

1. The queue to the laptop holds 16384 packets, about 23 MB if it is full.
2. One connection has at most 256 KB on the way to an app of the laptop. That round trip stays within the laptop, so it does not limit the speed.
3. The stack finds lost packets by selective acknowledgment only, not by their time (RACK). In the version that Connect uses, RACK does not count lost packets as gone, so after a timeout it sends about two at a time.

### T63 · Several packets at a time

1. On macOS up to 16 packets may wait for Connect (`UTUN_OPT_MAX_PENDING_PACKETS`) while at least a quarter of the last 64 packets are full, which is an upload. Connect reads all that wait then. With 64 or 128, uploads were not faster and small messages later. Without the option there is one at a time, as before.
   - Otherwise one packet may wait, and Connect reads one at a time. If an app writes 100 bytes at a time without Nagle's algorithm, macOS joins the pieces only while they cannot leave. With 16 packets such an app reached 21 instead of 35 MB/s.
   - Joined pieces look like an upload. If the packets get small again within a second, the next try takes twice as long, up to 16 seconds.
2. All packets that wait for the laptop go out in one write. Linux joins those of a connection to one large packet.
3. Nobody waits for more packets to come. A pause before a read makes everything slower.
4. The virtual adapter keeps 1360 bytes per packet. Larger ones would be faster, but wg-quick takes the size from the adapter with the default route, so WireGuard would send datagrams that the phone has to split, and some networks drop the parts.

## Contract tests

| ID | RED on the previous source | Checks |
|---|---|---|
| E1 | 15.2, 2.2 and 0.5 MB/s | `TestMuxCreditFollowsTheWay` and `CreditTunerTest`: at least 8 times as fast at 4, 30 and 130 ms, or the Wi-Fi is full |
| E2 | a line of 74 ms | `TestMuxCreditMakesNoLine`: 3, 10 and 30 MB/s with 1 and 4 streams, at least as fast as with 64 KB, no line that is much longer |
| E3 | 0.4 to 8 MB/s | `TestMuxCreditStandsFaltering`: a mobile network that changes every 50 ms and stops now and then, a Wi-Fi with 3 to 40 ms of jitter. The slowest 5 seconds count |
| E4 | — | `TestMuxCreditFollowsChanges`: 5 to 130 ms and back, 60 to 3 MB/s and back, each within 2 seconds |
| E5 | — | `TestMuxCreditGoesToFastStreams`: 20 small streams next to a large one |
| E6 | — | `TestMuxCreditIsBounded`, `TestMuxCreditStartsOver` |
| E7 | — | `scripts/test-transport.sh`: Connect with the phone code over real sockets |
| E8 | hundreds of packets get lost | `TestPacketBurst`: 32 downloads of a laptop that takes no packets for 100 ms now and then. No packet is missing |
| E9 | no end within 8 seconds | `TestPacketLossRecovers`: 100 packets, 50 ms and 300 ms of packets get lost. The download ends within 3 seconds more than three times the usual time |
| E10 | 46 MB/s for one upload and 43 for four on a Mac | real adapters and kernels of macOS and Linux with an emulated Wi-Fi, see below |
| E11 | one packet at a time | `TestPacketWritesTogether`, and `TestUTUNReadsWhatWaits` with a pair of sockets for the adapter. `TestUTUNFollowsThePackets`: uploads, confirmations and tiny pieces. The workflow "Check Mac default route": the option on a real adapter |

## Verification boundary

The numbers come from emulated lines on one computer. They show the limit of the apps, not of a network: a mobile network with 20 MB/s stays at 20 MB/s. Not shown: a real phone. A stop of the radio or a weak signal stays slow.
