package ai.twolab.relay;

/** A process restart gets a fresh in-memory access policy and meter. Never renew a bounded session. */
final class SessionRecovery {
    private SessionRecovery() {}

    static boolean eligible(boolean keepAwake, boolean temporary, int budgetMB, int stopMinutes) {
        return keepAwake && !temporary && budgetMB == 0 && stopMinutes == 0;
    }

    static boolean canResume(boolean eligible, int recordedBoot, int currentBoot,
                             long readyAt, long now) {
        return eligible && recordedBoot >= 0 && recordedBoot == currentBoot &&
                readyAt >= 0 && readyAt <= now;
    }

    static boolean timerEnded(int minutes, long readyAt, long now) {
        return minutes > 0 && now - readyAt >= minutes * 60_000L;
    }
}
