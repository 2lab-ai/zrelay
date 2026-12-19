set -euo pipefail
test "$RUNNER_ENVIRONMENT" = github-hosted
export LAB=$(mktemp -d)
javac --release 8 -d "$LAB" -sourcepath app/src/main/java tests/PeerPhone.java
(cd desktop && go test -mod=readonly -c -o "$LAB/driver" .)
(cd tests/mac-primary && go test -mod=mod -c -o "$LAB/peers" .)
test -c /dev/net/tun
cleanup() {
  for p in server client driver phone; do
    if [ -f "$LAB/$p.log" ]; then echo "--- $p"; tail -50 "$LAB/$p.log"; fi
  done
  for n in zrclient zrphone zrpeer; do
    sudo ip netns pids "$n" | xargs -r sudo kill || true
    sudo ip netns del "$n" || true
  done
}
trap cleanup EXIT
for ns in zrclient zrphone zrpeer; do
  sudo ip netns add "$ns"
  sudo ip -n "$ns" link set lo up
  sudo ip netns exec "$ns" sysctl -qw net.ipv4.ip_forward=0
done
sudo ip link add wifi netns zrclient type veth peer name ap netns zrphone
sudo ip link add upstream netns zrphone type veth peer name testnet netns zrpeer
link(){ sudo ip -n "$1" addr add "$3/24" dev "$2"; sudo ip -n "$1" link set "$2" up; }
link zrclient wifi 192.168.49.2
link zrphone ap 192.168.49.1
link zrphone upstream 192.0.2.1
link zrpeer testnet 192.0.2.2
sudo ip -n zrpeer route add default via 192.0.2.1
run(){ sudo ip netns exec "$1" env LAB="$LAB" ROLE="$2" TS_NO_LOGS_NO_SUPPORT=true "$LAB/$3" -test.v -test.run "^$4$" -test.timeout=130s > "$LAB/$2.log" 2>&1; }
ready(){ for count in $(seq 1 160); do if test -f "$LAB/$1"; then return 0; fi; sleep 0.2; done; echo "Missing $1"; return 1; }
sudo ip netns exec zrphone env LAB="$LAB" "$(command -v java)" -cp "$LAB" ai.twolab.relay.PeerPhone > "$LAB/phone.log" 2>&1 &
run zrclient driver driver TestDriver &
run zrpeer server peers TestPeers &
ready phone
ready driver-ready
ready peer
sudo ip -n zrclient route get 192.0.2.2
run zrclient client peers TestPeers
touch "$LAB/done"
sudo ip -n zrclient -s link show trial0
grep -q 'UDP to test peer network' "$LAB/phone.log"
