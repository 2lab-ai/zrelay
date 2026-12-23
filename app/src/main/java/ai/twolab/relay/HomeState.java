package ai.twolab.relay;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** What the screens say and show, and in which order. No Android dependencies. */
final class HomeState {
    private HomeState() {}

    enum Phase { OFF, WIFI_SETTINGS, STARTING, SHARING }

    static Phase phase(boolean running, boolean ready, boolean leavingForSettings, boolean starting) {
        if (ready) return Phase.SHARING;
        if (running) return Phase.STARTING;
        return leavingForSettings ? Phase.WIFI_SETTINGS : starting ? Phase.STARTING : Phase.OFF;
    }

    /** The words at the top of the home screen and the one action below them. */
    static final class Home {
        final String title, sentence;
        final Trouble.Fix fix;

        private Home(String title, String sentence, Trouble.Fix fix) {
            this.title = title;
            this.sentence = sentence;
            this.fix = fix;
        }
    }

    /**
     * A problem takes the place of the usual words. A sentence is there only when a person has to act.
     * After Android reopened the Wi-Fi, every device needs a new approval. Limited means that Android may
     * put the app to sleep to save battery.
     */
    static Home home(Phase phase, Trouble trouble, boolean reopened, boolean limited, boolean korean) {
        if (phase == Phase.STARTING) return new Home(reopened ? korean ? "전용 Wi-Fi를 복구하는 중" : "Restoring the private Wi-Fi"
                : korean ? "시작하는 중" : "Starting", "", Trouble.Fix.NONE);
        if (trouble != null) return new Home(trouble.title(korean), trouble.detail(korean), trouble.fix);
        if (phase != Phase.SHARING) return new Home(korean ? "공유 꺼짐" : "Sharing is off", "", Trouble.Fix.START);
        String title = korean ? "공유 중" : "Sharing";
        if (reopened) return new Home(title, korean ? "기기를 다시 승인하세요." : "Approve your devices again.", Trouble.Fix.NONE);
        if (limited) return new Home(title, korean ? "절전 때문에 느려지거나 끊길 수 있어요." : "Battery saving can slow it down or stop it.", Trouble.Fix.EXEMPT);
        return new Home(title, "", Trouble.Fix.NONE);
    }

    /** How well the internet answers: one word, and the time if it is known. */
    static final class Internet {
        static final int SLOW = 500;
        final String word, value;
        final boolean problem;
        private Internet(String word, String value, boolean problem) { this.word = word; this.value = value; this.problem = problem; }
    }

    /** Without recent traffic only Android's own check of the network is known. */
    static Internet internet(int reply, boolean checked, boolean korean) {
        if (reply < 0) return new Internet(korean ? "응답 없음" : "No reply", "", true);
        if (reply == 0 && !checked) return new Internet(korean ? "확인 안 됨" : "Not confirmed", "", false);
        if (reply == 0) return new Internet(korean ? "연결됨" : "Connected", "", false);
        String value = reply < 1000 ? reply + " ms" : String.format(java.util.Locale.ROOT, "%.1f s", reply / 1000d);
        boolean slow = reply >= Internet.SLOW;
        return new Internet(slow ? korean ? "느림" : "Slow" : korean ? "정상" : "Good", value, slow);
    }

    static String name(NetworkPolicy.Client client, boolean korean) {
        if (client.mac != null) return (client.temporary ? korean ? "노트북 " : "Laptop " : "Mac ") + MacTrust.code(client.mac).substring(0, 4);
        if (client.scope == NetworkPolicy.Scope.FULL) return korean ? "노트북" : "Laptop";
        return korean ? "다른 기기" : "Other device";
    }

    /** Only what is not the usual case. */
    static String exception(NetworkPolicy.Client client, boolean korean) {
        if (client.state == NetworkPolicy.DENIED) return korean ? "차단됨" : "Blocked";
        return client.scope == NetworkPolicy.Scope.WEB ? korean ? "웹 전용" : "Web only" : "";
    }

    static String asks(NetworkPolicy.Client client, boolean korean) {
        if (client.mac == null) return korean ? "다른 기기가 웹 사용을 요청해요" : "A device asks to use the web";
        if (client.temporary) return korean ? "노트북이 연결을 요청해요" : "A laptop asks to connect";
        return korean ? "Mac이 연결을 요청해요" : "A Mac asks to connect";
    }

    /** The oldest request comes first, so a later one never moves under a finger about to tap Allow. */
    static NetworkPolicy.Client request(List<NetworkPolicy.Client> clients) { return request(clients, 0); }

    /** The request a person chose to look at, while it still waits. Otherwise the oldest one. */
    static NetworkPolicy.Client request(List<NetworkPolicy.Client> clients, long chosen) {
        NetworkPolicy.Client first = null;
        for (NetworkPolicy.Client client : clients) if (client.needsApproval()) {
            if (client.requestId == chosen) return client;
            if (first == null || client.requestId < first.requestId) first = client;
        }
        return first;
    }

    /** The next request in line. After the last one comes the first. */
    static NetworkPolicy.Client after(List<NetworkPolicy.Client> clients, long shown) {
        NetworkPolicy.Client next = null;
        for (NetworkPolicy.Client client : clients)
            if (client.needsApproval() && client.requestId > shown && (next == null || client.requestId < next.requestId)) next = client;
        return next == null ? request(clients) : next;
    }

    static int waiting(List<NetworkPolicy.Client> clients) {
        int count = 0;
        for (NetworkPolicy.Client client : clients) if (client.needsApproval()) count++;
        return count;
    }

    /** Names the buttons below a request. Another request or another set of buttons is a new layout. */
    static String buttons(int generation, NetworkPolicy.Client client, boolean mayAllow) {
        return generation + "/" + client.requestId + (mayAllow ? "/allow" : "/block");
    }

    static boolean connected(NetworkPolicy.Client client) {
        return client.state == NetworkPolicy.ALLOWED && !client.needsApproval();
    }

    /** Problems on the live path, the one that stops everything first. */
    static List<Trouble> troubles(boolean quotaUsed, boolean checking, boolean offline, boolean discoveryFailed) {
        List<Trouble> found = new ArrayList<>();
        if (quotaUsed) found.add(Trouble.QUOTA);
        if (checking) found.add(Trouble.CHECKING);
        if (offline) found.add(Trouble.NO_INTERNET);
        if (discoveryFailed) found.add(Trouble.DISCOVERY);
        return found;
    }

    static boolean mayAllow(List<Trouble> troubles) {
        return !troubles.contains(Trouble.QUOTA) && !troubles.contains(Trouble.CHECKING);
    }

    /** A laptop is its key. A browser is its address, until the same address gets every port. */
    private static String device(NetworkPolicy.Client client) {
        return client.mac != null ? client.mac : client.ip + "/" + client.scope;
    }

    /** What is connected already when a person starts to add a device. */
    static Set<String> connectedDevices(List<NetworkPolicy.Client> clients) {
        Set<String> devices = new HashSet<>();
        for (NetworkPolicy.Client client : clients) if (connected(client)) devices.add(device(client));
        return devices;
    }

    /**
     * The device that a person is adding, once it is connected. Another phone has web access and no key.
     * A laptop has a key or every port. With All apps off it is a browser like any other.
     */
    static NetworkPolicy.Client added(List<NetworkPolicy.Client> clients, Set<String> before, boolean phone, boolean allApps) {
        for (NetworkPolicy.Client client : clients) {
            boolean laptop = client.mac != null || client.scope == NetworkPolicy.Scope.FULL;
            if (connected(client) && (phone ? !laptop : laptop || !allApps) && !before.contains(device(client))) return client;
        }
        return null;
    }

    /** Ignore taps for a moment after other buttons take the same place on the screen. */
    static final class TapGuard {
        static final long SETTLE = 700;
        private String shown = "";
        private long since;

        void show(String layout, long now) {
            if (layout.equals(shown)) return;
            shown = layout;
            since = now;
        }

        /** The window comes to the front with the same buttons. */
        void restart(long now) { since = now; }

        boolean ready(String layout, long now) { return layout.equals(shown) && now - since >= SETTLE; }
    }

    /** The dark screen follows the last touch, whatever else waits. A new request or problem lights it once. */
    static final class Dimmer {
        static final long AFTER = 20_000, AGAIN = 60_000;
        private final Map<String, Long> seen = new HashMap<>();
        private long session, lit, woke = -TapGuard.SETTLE;
        private boolean dark, asked;

        void touch(long now) { lit = now; }
        boolean due(long now) { return now - lit >= AFTER; }

        void darken() { dark = true; }

        /** The home screen has the focus again. That can take seconds after it resumes. */
        void back(long now) {
            if (dark) woke = now;
            dark = false;
            lit = now;
        }

        /** The buttons of the last request go away and the rest of the screen moves into their place. */
        void asked(boolean now, long at) {
            if (asked && !now) woke = at;
            asked = now;
        }

        /** The tap that ends the dark screen or a request, or a second one right behind it, was not meant for a button. */
        boolean settling(long now) { return dark || now - woke < TapGuard.SETTLE; }

        /** True once for each reason. One that comes back within a minute is still the same. */
        boolean news(long session, List<NetworkPolicy.Client> clients, List<Trouble> troubles, long now) {
            if (session != this.session) {
                this.session = session;
                seen.clear();
                lit = now;
            }
            seen.values().removeIf(last -> now - last >= AGAIN);
            boolean fresh = false;
            for (NetworkPolicy.Client client : clients)
                if (client.needsApproval()) fresh |= seen.put("request " + client.requestId, now) == null;
            // The Wi-Fi check ends by itself and asks nothing of a person.
            for (Trouble trouble : troubles)
                if (trouble != Trouble.CHECKING) fresh |= seen.put(trouble.name(), now) == null;
            if (fresh) lit = now;
            return fresh;
        }
    }

    /** Bytes per second for one device, smoothed over a few samples. */
    static final class Speed {
        private long rx = -1, tx, at;
        private double down, up;

        void sample(long received, long sent, long now) {
            if (rx < 0 || received < rx || sent < tx) {
                rx = received;
                tx = sent;
                at = now;
                down = up = 0;
                return;
            }
            long elapsed = now - at;
            if (elapsed < 400) return;
            double weight = Math.min(1, elapsed / 2400d);
            down += weight * ((received - rx) * 1000d / elapsed - down);
            up += weight * ((sent - tx) * 1000d / elapsed - up);
            // A finished transfer reads as zero instead of a long tail of single bytes.
            if (down < 50) down = 0;
            if (up < 50) up = 0;
            rx = received;
            tx = sent;
            at = now;
        }

        long down() { return Math.round(down); }
        long up() { return Math.round(up); }
    }
}
