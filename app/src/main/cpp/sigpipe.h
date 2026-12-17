#ifndef ZRELAY_SIGPIPE_H
#define ZRELAY_SIGPIPE_H

#include <errno.h>
#include <pthread.h>
#include <signal.h>
#include <time.h>

/* One guard per bulk direction. Only the I/O thread enters and leaves it.
 * The cancellation thread just shuts down sockets. */
#define ZR_UNBLOCK 1
#define ZR_DRAIN 2
static int zr_enter(void) {
    sigset_t pipe, previous, pending;
    sigemptyset(&pipe);
    sigaddset(&pipe, SIGPIPE);
    if (pthread_sigmask(SIG_BLOCK, &pipe, &previous) != 0) return -1;
    int state = sigismember(&previous, SIGPIPE) ? 0 : ZR_UNBLOCK;
    if (sigpending(&pending) != 0) {
        if (state & ZR_UNBLOCK) pthread_sigmask(SIG_UNBLOCK, &pipe, NULL);
        return -1;
    }
    if (!sigismember(&pending, SIGPIPE)) state |= ZR_DRAIN;
    return state;
}

static void zr_leave(int state) {
    sigset_t pipe, pending;
    sigemptyset(&pipe);
    sigaddset(&pipe, SIGPIPE);
    /* Preserve a pre-existing pending signal. Standard signals coalesce. */
    if (state & ZR_DRAIN) {
        if (sigpending(&pending) != 0) return;
        if (sigismember(&pending, SIGPIPE)) {
            struct timespec zero = {0, 0};
            int got;
            do { got = sigtimedwait(&pipe, NULL, &zero); } while (got < 0 && errno == EINTR);
            if (got < 0 && errno != EAGAIN) return;
        }
    }
    if (state & ZR_UNBLOCK) pthread_sigmask(SIG_UNBLOCK, &pipe, NULL);
}
#endif
