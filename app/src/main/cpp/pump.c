#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include "pump.h"

#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <stddef.h>
#include <sys/socket.h>
#include <unistd.h>

#if defined(__aarch64__)
#define ZR_HELPER __attribute__((visibility("hidden")))
#else
#define ZR_HELPER static
#endif

/* Called immediately after splice fails, before anything can change errno.
 * Only the source side can fall back without first draining the pipe. */
ZR_HELPER int zr_splice_error(void) {
    switch (errno) {
        case EINTR:
            return ZR_INTERRUPTED;
        case EINVAL:
        case ENOSYS:
        case EOPNOTSUPP:
        case EXDEV:
        case ESPIPE:
        case EAGAIN:
        case EPERM:
        case EACCES:
            return ZR_RESUME;
        default:
            return ZR_TERMINAL;
    }
}

/* Partial splice writes already removed their bytes from the pipe. Drain only
 * the remaining suffix, then report the full batch for the caller's counters. */
ZR_HELPER int zr_finish_batch(int pipe_read, int dst, int left, int total) {
    unsigned char buf[8192];
    while (left > 0) {
        size_t want = (size_t)left < sizeof(buf) ? (size_t)left : sizeof(buf);
        ssize_t n;
        do {
            n = read(pipe_read, buf, want);
        } while (n < 0 && errno == EINTR);
        if (n <= 0) return ZR_TERMINAL;
        ssize_t pos = 0;
        while (pos < n) {
            ssize_t sent = send(dst, buf + pos, (size_t)(n - pos), MSG_NOSIGNAL);
            if (sent > 0) {
                pos += sent;
                continue;
            }
            if (sent < 0 && errno == EINTR) continue;
            if (sent < 0 && errno == EAGAIN) {
                struct pollfd fd = { .fd = dst, .events = POLLOUT };
                int rc;
                do {
                    rc = poll(&fd, 1, -1);
                } while (rc < 0 && errno == EINTR);
                if (rc > 0 && (fd.revents & POLLOUT) &&
                        !(fd.revents & (POLLHUP | POLLERR | POLLNVAL))) continue;
            }
            return ZR_TERMINAL;
        }
        left -= (int)n;
    }
    return -(ZR_DRAINED_BASE + total);
}

#if !defined(__aarch64__)
int zr_pump(int src, int dst, int pipe_read, int pipe_write) {
    ssize_t total;
    for (;;) {
        total = splice(src, NULL, pipe_write, NULL, ZR_BATCH, 0);
        if (total >= 0) break;
        int status = zr_splice_error();
        if (status != ZR_INTERRUPTED) return status;
    }
    ssize_t left = total;
    while (left > 0) {
        ssize_t n = splice(pipe_read, NULL, dst, NULL, (size_t)left, 0);
        if (n > 0) {
            left -= n;
            continue;
        }
        if (n < 0) {
            int status = zr_splice_error();
            if (status == ZR_INTERRUPTED) continue;
            if (status == ZR_TERMINAL) return status;
        }
        return zr_finish_batch(pipe_read, dst, (int)left, (int)total);
    }
    return (int)total;
}
#endif
