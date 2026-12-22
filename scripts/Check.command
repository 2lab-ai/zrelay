#!/bin/bash
set -u -o pipefail
export LC_ALL=C

lang=ko
if [[ ${1:-} == -lang && ${2:-} == en ]]; then lang=en; fi
message() {
    if [[ $lang == en ]]; then printf '%s' "$1"; else printf '%s' "$2"; fi
}
finish() {
    printf '\n%s\n' "$(message "$2" "$3")"
    if [[ -t 0 ]]; then
        read -r -p "$(message 'Press Enter to close. ' 'Enter를 누르면 닫힙니다. ')" _ || :
    fi
    exit "$1"
}

relay_interface() {
    /usr/sbin/netstat -rn -f inet | /usr/bin/awk '
      $1 == "default" && $3 !~ /I/ {
          count++
          if ($2 == "198.18.0.2" && $3 ~ /U/ && $3 ~ /G/ && $3 !~ /[RB]/ && $4 ~ /^utun[0-9]+$/) dev=$4
      }
      END {
          if (count != 1 || dev == "") exit 1
          print dev
      }'
}

printf 'zRelay · %s\n' "$(message 'Tailscale connection check' 'Tailscale 연결 검사')"
iface=$(relay_interface) || finish 1 'The temporary default route is missing. This usually means that the Mac’s default gateway is not the phone, for example because Ethernet is active. Disconnect the other network, connect zRelay and try again.' '임시 기본 경로가 없습니다. 이더넷이 켜져 있는 등 Mac의 기본 게이트웨이가 휴대전화가 아닐 때 주로 생깁니다. 다른 네트워크를 끊고 zRelay로 연결한 뒤 다시 실행하세요.'
printf '%s  %s → 198.18.0.2\n' "$(message 'Default' '기본 경로')" "$iface"
cli=/opt/homebrew/bin/tailscale
if [[ $(/usr/bin/uname -m) == x86_64 && -x /usr/local/opt/tailscale/bin/tailscale ]]; then
    cli=/usr/local/opt/tailscale/bin/tailscale
fi
[[ -x "$cli" ]] || finish 1 'Homebrew Tailscale CLI not found.' 'Homebrew Tailscale 명령을 찾을 수 없습니다.'

data=$(/usr/bin/curl -q --noproxy '*' -4 -sS --max-time 10 -o /dev/null \
    -w '%{http_code} %{local_ip} %{remote_ip}' 'https://controlplane.tailscale.com/key?v=148') \
    || finish 1 'HTTPS connection to the control server failed.' '제어 서버에 HTTPS로 연결하지 못했습니다.'
read -r code src ip extra <<< "$data"
[[ "$code" == 200 ]] || finish 1 "The control server returned HTTP $code." "제어 서버에서 HTTP $code 응답을 받았습니다. 검사를 중단합니다."
[[ "$src" == 198.18.0.1 ]] || finish 1 'HTTPS traffic did not use the zRelay tunnel.' 'HTTPS가 zRelay 터널을 통과하지 않았습니다.'
[[ "$ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ && -z "$extra" ]] || finish 1 'Cannot determine the server IPv4 address.' '서버 IPv4 주소를 확인하지 못했습니다.'
printf 'HTTPS      HTTP 200 · %s → %s:443\n' "$src" "$ip"
check_route() {
    [[ "$(relay_interface)" == "$iface" ]] || finish 1 'The default route changed. Try again.' '검사 도중 기본 경로가 바뀌었습니다. 다시 실행하세요.'
}
check_route

if ! reply=$("$cli" debug localapi POST \
    "/localapi/v0/debug-dial-types?ip=$ip&port=443&network=tcp4" 2>&1); then
    case "$reply" in
        *403*|*'access denied'*) finish 1 'Local diagnostics permission denied.' '로컬 진단 권한이 없습니다. 데몬의 연결 상태는 확인하지 못했습니다.' ;;
        *) finish 1 'Could not request diagnostics from the Homebrew Tailscale daemon.' 'Homebrew Tailscale 데몬에 진단을 요청하지 못했습니다.' ;;
    esac
fi

dial_status() {
    /usr/bin/awk -v label="[$1]" '$1 == label && $2 ~ /^connected=(true|false)$/ {print $2}' <<< "$reply"
}
system=$(dial_status SystemDial)
bare=$(dial_status BareDial)
missing=$(message 'No result' '결과 없음')
printf 'SystemDial %s\nBareDial   %s\n' "${system:-$missing}" "${bare:-$missing}"
check_route
case "$system/$bare" in
    connected=true/connected=true) finish 0 'Control server TCP connection succeeded. Sign-in and peer traffic were not tested.' '제어 서버 TCP 연결에 성공했습니다. 로그인과 기기 간 통신은 검사하지 않았습니다.' ;;
    connected=false/connected=true) finish 1 'TCP works, but the Tailscale control path failed.' '일반 TCP 연결은 성공했지만 Tailscale 제어 경로는 실패했습니다.' ;;
    */connected=false) finish 1 'TCP connection failed. Check zRelay.' '일반 TCP 연결에 실패했습니다. zRelay 연결을 확인하세요.' ;;
    *) finish 1 'Incomplete diagnostic results.' '데몬의 진단 결과가 불완전합니다.' ;;
esac
