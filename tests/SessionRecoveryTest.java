package ai.twolab.relay;

public final class SessionRecoveryTest {
    public static void main(String[] args) {
        assert SessionRecovery.eligible(true, false, 0, 0);
        assert !SessionRecovery.eligible(false, false, 0, 0);
        assert !SessionRecovery.eligible(true, true, 0, 0);
        assert !SessionRecovery.eligible(true, false, 1, 0);
        assert !SessionRecovery.eligible(true, false, 0, 1);
        assert SessionRecovery.canResume(true, 3, 3, 10L, 40000L);
        assert !SessionRecovery.canResume(false, 3, 3, 10L, 40000L);
        assert !SessionRecovery.canResume(true, 3, 4, 10L, 40000L);
        assert !SessionRecovery.canResume(true, -1, -1, 10L, 40000L);
        assert !SessionRecovery.canResume(true, 3, 3, -1L, 40000L);
        assert !SessionRecovery.canResume(true, 3, 3, 100L, 50L);
        assert !SessionRecovery.timerEnded(0, 0L, Long.MAX_VALUE);
        assert !SessionRecovery.timerEnded(1, 9000L, 68999L);
        assert SessionRecovery.timerEnded(1, 9000L, 69000L);
        assert SessionRecovery.timerEnded(1440, 0L, 86400000L);
        System.out.println("SessionRecoveryTest PASS");
    }
}
