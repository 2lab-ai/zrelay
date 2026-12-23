// Every sentence of the engine that the window explains. The engine sends no
// codes, so check-sentences.py compares this table with the engine's source.
#include "status.h"
#include <string.h>

#define SAYS(en, ko) {en, ko}
#define RETRY_AND_ALLOW {"Retry and enter the administrator password in the system window.", "다시 시도하고 시스템 창에 관리자 암호를 입력하세요."}

const Reason reasons[] = {
    // The phone decides.
    {.name = "blocked", .hop = PHONE, .word = {"Blocked", "차단됨"}, .action = RETRY_NOW,
     .engine = {SAYS("The phone blocked this computer. Unblock the matching IP and try again.",
                     "휴대폰에서 이 컴퓨터를 차단했습니다. 일치하는 IP를 차단 해제하고 다시 시도하세요.")},
     .title = {"Blocked on the phone", "휴대폰에서 차단됨"},
     .note = {"Unblock this laptop in zRelay on the phone, then retry.", "휴대폰의 zRelay에서 이 노트북을 차단 해제한 뒤 다시 시도하세요."}},
    {.name = "data-limit", .hop = PHONE, .word = {"Limit reached", "한도 도달"}, .action = RETRY_NOW, .retried = TRUE,
     .engine = {SAYS("The phone's data limit was reached. Increase the limit and retry.",
                     "휴대폰의 공유 한도를 소진했습니다. 한도를 늘린 뒤 다시 시도하세요.")},
     .title = {"Phone data limit reached", "휴대폰 데이터 한도 도달"},
     .note = {"Raise the data limit in zRelay on the phone. This laptop keeps trying.",
              "휴대폰의 zRelay에서 데이터 한도를 늘리세요. 노트북은 계속 시도하고 있습니다."}},
    {.name = "cannot-allow", .hop = PHONE, .word = {"No approval", "승인 불가"}, .action = RETRY_NOW, .retried = TRUE,
     .engine = {SAYS("Phone approval is unavailable. Restart sharing with All apps on.",
                     "휴대폰의 승인을 시작할 수 없습니다. 모든 앱을 켜고 공유를 다시 여세요.")},
     .title = {"Phone cannot allow laptops now", "휴대폰에서 승인할 수 없음"},
     .note = {"Turn on All apps on the phone and start sharing again. This laptop keeps trying.",
              "휴대폰에서 모든 앱을 켜고 공유를 다시 시작하세요. 노트북은 계속 시도하고 있습니다."}},
    {.name = "not-confirmed", .hop = PHONE, .word = {"Not confirmed", "확인 안 됨"}, .action = RETRY_NOW, .retried = TRUE,
     .engine = {SAYS("Could not verify Connect. If this IP has an earlier approval, block it and unblock it on the phone before retrying.",
                     "Connect 승인을 확인하지 못했습니다. 이 IP에 이전 승인이 남아 있으면 휴대폰에서 차단한 뒤 차단 해제하고 다시 시도하세요.")},
     .title = {"Approval not confirmed", "승인을 확인하지 못함"},
     .note = {"Block this laptop on the phone, unblock it and allow the new request. This laptop keeps trying.",
              "휴대폰에서 이 노트북을 차단했다가 차단 해제한 뒤 새 요청을 승인하세요. 노트북은 계속 시도하고 있습니다."}},
    {.name = "phone-update", .hop = PHONE, .word = {"Update needed", "업데이트 필요"}, .action = RETRY_NOW, .retried = TRUE,
     .engine = {SAYS("Update zRelay on your phone to use signed Connect approval.",
                     "Connect 서명 승인을 사용하려면 휴대폰의 zRelay를 업데이트하세요.")},
     .title = {"Phone app needs an update", "휴대폰 앱 업데이트 필요"},
     .note = {"Update zRelay on the phone and start sharing again. This laptop keeps trying.",
              "휴대폰의 zRelay를 업데이트하고 공유를 다시 시작하세요. 노트북은 계속 시도하고 있습니다."}},

    // The connection between the two.
    {.name = "lost-phone", .hop = PHONE,
     .engine = {SAYS("Lost contact with the phone. Trying again.", "휴대폰과 연결이 끊겼습니다. 다시 시도하고 있습니다.")},
     .again = {"The phone does not answer. zRelay connects by itself when it does.", "휴대폰이 응답하지 않습니다. 응답하면 자동으로 연결합니다."},
     .late = {"The phone does not answer. Check that it is near and still sharing.", "휴대폰이 응답하지 않습니다. 가까이 있고 공유 중인지 확인하세요."}},
    {.name = "lost-contact", .hop = PHONE, .word = {"No reply", "응답 없음"}, .action = RETRY_NOW, .helper = TRUE,
     .engine = {SAYS("Lost contact with the phone. Check Wi-Fi and retry.", "휴대폰과 연결이 끊겼습니다. Wi-Fi를 확인하고 다시 시도하세요.")},
     .title = {"Phone connection lost", "휴대폰과 연결 끊김"},
     .note = {"Check that the phone is near and still sharing, then retry.", "휴대폰이 가까이 있고 공유 중인지 확인한 뒤 다시 시도하세요."}},
    {.name = "lost-session", .hop = PHONE,  // This can also happen while Linux still asks for the password.
     .engine = {SAYS("The phone started a new sharing session.", "휴대폰에서 공유를 새로 시작했습니다.")},
     .again = {"The phone started sharing again. zRelay asks for a new approval.", "휴대폰에서 공유를 다시 시작했습니다. 새로 승인을 요청합니다."}},
    {.name = "lost-unconfirmed", .hop = PHONE,
     .engine = {SAYS("All apps needs the approved phone on this Wi-Fi.", "이 Wi-Fi에서 휴대폰 연결과 노트북 승인을 확인하세요.")},
     .again = {"The phone has not confirmed the approval yet. zRelay keeps trying.", "휴대폰이 아직 승인을 확인해 주지 않았습니다. 계속 시도하고 있습니다."},
     .late = {"The phone does not confirm the approval. Stop sharing on it and start again.", "휴대폰이 승인을 확인해 주지 않습니다. 휴대폰에서 공유를 껐다 켜세요."}},
    {.name = "lost-approval", .hop = PHONE, .helper = TRUE,
     .engine = {SAYS("The phone’s approval ended. Allow this laptop on the phone again.", "휴대폰 승인이 끝났습니다. 휴대폰에서 이 노트북을 다시 승인하세요.")},
     .again = {"The approval on the phone ended. zRelay asks for a new one.", "휴대폰의 승인이 끝났습니다. 새로 승인을 요청합니다."}},

    // This laptop.
    {.name = "no-password", .hop = LAPTOP, .word = {"No permission", "권한 없음"}, .action = RETRY_NOW, .helper = TRUE, .needs = TRUE,
     .engine = {SAYS("Administrator access is required for All apps.", "모든 앱 연결에는 관리자 권한이 필요합니다.")},
     .title = {"Administrator password needed", "관리자 암호 필요"}, .note = RETRY_AND_ALLOW},
    {.name = "setup-failed", .hop = LAPTOP, .word = {"Not set up", "설정 안 됨"}, .action = RETRY_NOW, .helper = TRUE, .needs = TRUE,
     .engine = {SAYS("Could not start network routes. Check Wi-Fi and permissions, then retry.",
                     "네트워크 경로 설정 실패. Wi-Fi와 권한을 확인하고 다시 시도하세요."),
                SAYS("Network helper stopped. Check permissions and retry.", "네트워크 연결이 중단됐습니다. 권한을 확인한 뒤 다시 시도하세요.")},
     .title = {"Laptop setup did not finish", "노트북 설정이 끝나지 않음"}, .note = RETRY_AND_ALLOW,
     .again = {"The setup of this laptop did not finish. zRelay keeps trying.", "이 노트북의 설정이 끝나지 않았습니다. 계속 시도하고 있습니다."}},
    {.name = "helper-stopped", .hop = LAPTOP, .word = {"Stopped", "중단됨"}, .action = RETRY_NOW, .helper = TRUE,
     .engine = {SAYS("The network helper stopped. Retry and allow it again.", "네트워크 도우미가 종료됐습니다. 다시 시도한 뒤 권한을 허용하세요."),
                SAYS("Network helper stopped. Check Wi-Fi and retry.", "연결이 중단됐습니다. Wi-Fi를 확인하고 다시 시도하세요.")},
     .title = {"Connection stopped on this laptop", "이 노트북에서 연결이 중단됨"}, .note = RETRY_AND_ALLOW,
     .again = {"The connection stopped on this laptop. zRelay connects again by itself.", "이 노트북에서 연결이 중단됐습니다. 자동으로 다시 연결합니다."}},
    {.name = "helper-silent", .hop = LAPTOP, .word = {"No reply", "응답 없음"}, .helper = TRUE,
     .engine = {SAYS("The network helper is not responding. Trying again.", "네트워크 도우미가 응답하지 않습니다. 다시 시도하고 있습니다.")},
     .again = {"zRelay-Connect stopped replying on this laptop. zRelay connects again by itself.",
               "이 노트북의 zRelay-Connect가 응답하지 않습니다. 자동으로 다시 연결합니다."}},
    {.name = "routes", .hop = LAPTOP, .word = {"Not set up", "설정 안 됨"}, .action = RETRY_NOW, .retried = TRUE, .helper = TRUE, .needs = TRUE,
     .engine = {SAYS("Check the phone’s Wi-Fi link and other VPN routes.", "휴대폰 Wi-Fi 연결과 다른 VPN 경로를 확인하세요.")},
     .title = {"Network routes not set", "네트워크 경로를 설정하지 못함"},
     .note = {"Turn off other VPNs and stay on the phone’s Wi-Fi. This laptop keeps trying.",
              "다른 VPN을 끄고 휴대폰 Wi-Fi 연결을 유지하세요. 노트북은 계속 시도하고 있습니다."}},
    {.name = "dns", .hop = LAPTOP, .word = {"No DNS", "DNS 없음"}, .action = RETRY_NOW, .retried = TRUE, .helper = TRUE, .needs = TRUE,
     .engine = {SAYS("Could not set temporary DNS. Turn on systemd-resolved and check other VPNs.",
                     "임시 DNS를 설정하지 못했습니다. systemd-resolved를 켜고 다른 VPN을 확인하세요.")},
     .title = {"DNS not set", "DNS를 설정하지 못함"},
     .note = {"Turn on systemd-resolved and turn off other VPNs. This laptop keeps trying.",
              "systemd-resolved를 켜고 다른 VPN을 끄세요. 노트북은 계속 시도하고 있습니다."}},
    {.name = "adapter", .hop = LAPTOP, .word = {"No adapter", "어댑터 없음"}, .action = RETRY_NOW, .retried = TRUE, .helper = TRUE, .needs = TRUE,
     .engine = {SAYS("Could not start the network adapter. Keep the files of the ZIP together and close other VPNs.",
                     "네트워크 어댑터를 시작하지 못했습니다. ZIP의 파일을 한 폴더에 두고 다른 VPN을 종료하세요.")},
     .title = {"Network adapter did not start", "네트워크 어댑터가 시작되지 않음"},
     .note = {"Quit other VPNs and other copies of zRelay. This laptop keeps trying.",
              "다른 VPN과 따로 실행 중인 zRelay를 종료하세요. 노트북은 계속 시도하고 있습니다."}},
    {.name = "cleanup", .hop = LAPTOP, .word = {"Check needed", "확인 필요"}, .action = RETRY_NOW, .helper = TRUE,
     .engine = {SAYS("Could not confirm that network settings were restored. Check this laptop’s routes and DNS.",
                     "네트워크 설정 복구를 확인하지 못했습니다. 노트북의 경로와 DNS를 확인하세요."),
                SAYS("Could not verify network cleanup.", "네트워크 설정 복구를 확인하지 못했습니다.")},
     .title = {"Network settings not confirmed", "네트워크 설정 복구를 확인하지 못함"},
     .note = {"Retry. If this laptop is offline without zRelay, restart it.", "다시 시도하세요. zRelay 없이도 인터넷이 안 되면 노트북을 다시 시작하세요."}},
    {.name = "no-browser", .hop = LAPTOP, .word = {"No browser", "브라우저 없음"}, .action = RETRY_NOW,
     .engine = {SAYS("No supported browser found in its default location. See manual setup on your phone.",
                     "지원하는 브라우저를 기본 설치 위치에서 찾지 못했습니다. 휴대폰의 수동 설정 안내를 확인하세요")},
     .title = {"No browser found", "브라우저를 찾지 못함"},
     .note = {"Install Chrome, Chromium or Edge, or turn on All apps on the phone. Then retry.",
              "Chrome, Chromium, Edge 중 하나를 설치하거나 휴대폰에서 모든 앱을 켠 뒤 다시 시도하세요."}},
    {.name = "running", .hop = LAPTOP, .word = {"In use elsewhere", "다른 곳에서 사용 중"}, .action = RETRY_NOW,
     .engine = {SAYS("Connect is already running. Quit it first or check -autostart status.",
                     "Connect가 이미 실행 중입니다. 먼저 종료하거나 -autostart status로 확인하세요.")},
     .title = {"Connect is already running", "Connect가 이미 실행 중"},
     .note = {"Quit the other zRelay Connect on this laptop, then retry.", "이 노트북에서 실행 중인 다른 zRelay Connect를 종료한 뒤 다시 시도하세요."}},
    {.name = "record", .hop = LAPTOP, .word = {"Pairing needed", "등록 필요"}, .action = PAIR_AGAIN,
     .engine = {SAYS("The paired phone record is damaged. Use -forget to clear it and pair again.",
                     "저장한 휴대폰 정보가 손상됐습니다. -forget 으로 지우고 다시 연결하세요.")},
     .title = {"Saved phone is unreadable", "저장된 휴대폰을 읽을 수 없음"},
     .note = {"Pair the phone again. You need its 12-character code.", "휴대폰을 다시 등록하세요. 휴대폰의 12자리 코드가 필요합니다."}},

    // What this window notices without a word of the engine.
    {.name = "missing", .hop = LAPTOP, .word = {"Not started", "시작 안 됨"}, .action = RETRY_NOW,
     .title = {"zRelay-Connect did not start", "zRelay-Connect를 시작하지 못함"},
     .note = {"Keep all files of the ZIP in one folder and allow zRelay-Connect to run. Then retry.",
              "ZIP의 파일을 모두 한 폴더에 두고 zRelay-Connect에 실행 권한을 준 뒤 다시 시도하세요."}},
    {.name = "stopped", .hop = LAPTOP, .word = {"Stopped", "중단됨"}, .action = RETRY_NOW,
     .title = {"Connect stopped unexpectedly", "Connect가 예기치 않게 종료됨"},
     .note = {"Retry. If this laptop stays offline, restart it.", "다시 시도하세요. 노트북 인터넷이 계속 안 되면 노트북을 다시 시작하세요."}},
};
const guint reason_count = G_N_ELEMENTS(reasons);

const Reason *reason_named(const char *name) {
    for (guint i = 0; i < reason_count; i++)
        if (!strcmp(reasons[i].name, name)) return &reasons[i];
    return NULL;
}

const Reason *reason_for(const char *sentence) {
    for (guint i = 0; i < reason_count; i++)
        for (guint k = 0; k < G_N_ELEMENTS(reasons[i].engine) && reasons[i].engine[k].en; k++)
            if (!strcmp(sentence, reasons[i].engine[k].en) || !strcmp(sentence, reasons[i].engine[k].ko)) return &reasons[i];
    return NULL;
}
