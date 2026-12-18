// Linux datagram ping sockets supply the identifier and calculate the checksum.
#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include <errno.h>
#include <netinet/in.h>
#include <poll.h>
#include <stdint.h>
#include <string.h>
#include <sys/random.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>
#ifdef __ANDROID__
#include <android/multinetwork.h>
#include <jni.h>
#endif

enum { ECHO_SIZE = 24, ECHO_ERROR = -1, ECHO_TIMEOUT = -2, ECHO_REPLY_ERROR = -3 };
union endpoint {
    struct sockaddr sa;
    struct sockaddr_in v4;
    struct sockaddr_in6 v6;
};

static int64_t micros(void) {
    struct timespec ts;
    if (clock_gettime(CLOCK_MONOTONIC, &ts) != 0) return -1;
    return (int64_t)ts.tv_sec * 1000000 + ts.tv_nsec / 1000;
}

static int matches(const union endpoint *dest, const union endpoint *from,
                   const uint8_t *request, uint16_t id, const uint8_t *reply, ssize_t size) {
    int v6 = dest->sa.sa_family == AF_INET6;
    if (size != ECHO_SIZE || from->sa.sa_family != dest->sa.sa_family ||
        reply[0] != (v6 ? 129 : 0) || reply[1] != 0 ||
        memcmp(reply + 4, &id, 2) || memcmp(reply + 6, request + 6, ECHO_SIZE - 6))
        return 0;
    if (v6) return IN6_ARE_ADDR_EQUAL(&dest->v6.sin6_addr, &from->v6.sin6_addr);
    return dest->v4.sin_addr.s_addr == from->v4.sin_addr.s_addr;
}

static int64_t exchange(int fd, const union endpoint *dest, int timeout_ms) {
    int v6 = dest->sa.sa_family == AF_INET6;
    socklen_t len = v6 ? sizeof(dest->v6) : sizeof(dest->v4);
    uint8_t request[ECHO_SIZE] = {v6 ? 128 : 8}, reply[ECHO_SIZE + 1];
    // Sequence and a 128-bit nonce, never supplied by the requester.
    if (getrandom(request + 6, ECHO_SIZE - 6, GRND_NONBLOCK) != ECHO_SIZE - 6) return ECHO_ERROR;
    int64_t start = micros();
    if (start < 0 || sendto(fd, request, sizeof(request), 0, &dest->sa, len) != ECHO_SIZE)
        return ECHO_ERROR;

    // After sendto succeeds, even a local receive failure costs one request.
    union endpoint local;
    socklen_t local_len = sizeof(local);
    if (getsockname(fd, &local.sa, &local_len) || local_len != len) return ECHO_REPLY_ERROR;
    uint16_t id = v6 ? local.v6.sin6_port : local.v4.sin_port;
    struct pollfd p = {.fd = fd, .events = POLLIN};
    for (;;) {
        int64_t now = micros();
        if (now < start) return ECHO_REPLY_ERROR;
        int64_t remaining = timeout_ms * 1000LL - (now - start);
        if (remaining <= 0) return ECHO_TIMEOUT;
        int n = poll(&p, 1, (int)((remaining + 999) / 1000));
        if (n < 0 && errno == EINTR) continue;
        if (n == 0) return ECHO_TIMEOUT;
        if (n < 0 || !(p.revents & POLLIN)) return ECHO_REPLY_ERROR;
        union endpoint from;
        socklen_t from_len = sizeof(from);
        ssize_t count = recvfrom(fd, reply, sizeof(reply), MSG_DONTWAIT, &from.sa, &from_len);
        if (count < 0) {
            if (errno == EINTR || errno == EAGAIN) continue;
            return ECHO_REPLY_ERROR;
        }
        if (from_len == len && matches(dest, &from, request, id, reply, count)) {
            int64_t elapsed = micros() - start;
            if (elapsed < 0) return ECHO_REPLY_ERROR;
            return elapsed >= timeout_ms * 1000LL ? ECHO_TIMEOUT : elapsed;
        }
    }
}

static int64_t ping_once(uint64_t network, const uint8_t *address, int length) {
    union endpoint dest = {0};
    if (length == 4) {
        dest.v4.sin_family = AF_INET;
        memcpy(&dest.v4.sin_addr, address, 4);
    } else if (length == 16) {
        dest.v6.sin6_family = AF_INET6;
        memcpy(&dest.v6.sin6_addr, address, 16);
    } else return ECHO_ERROR;

    int fd = socket(dest.sa.sa_family, SOCK_DGRAM | SOCK_NONBLOCK | SOCK_CLOEXEC,
                    length == 4 ? IPPROTO_ICMP : IPPROTO_ICMPV6);
    if (fd < 0) return ECHO_ERROR;
#ifdef __ANDROID__
    if (!network || android_setsocknetwork(network, fd) != 0) {
        close(fd);
        return ECHO_ERROR;
    }
#else
    (void)network;
#endif
    int64_t result = exchange(fd, &dest, 2000);
    close(fd);
    return result;
}

#ifdef __ANDROID__
JNIEXPORT jlong JNICALL
Java_ai_twolab_relay_IcmpEcho_probe(JNIEnv *env, jclass cls, jlong network, jbyteArray bytes) {
    (void)cls;
    uint8_t address[16];
    jsize n = (*env)->GetArrayLength(env, bytes);
    if (n != 4 && n != 16) return ECHO_ERROR;
    (*env)->GetByteArrayRegion(env, bytes, 0, n, (jbyte *)address);
    if ((*env)->ExceptionCheck(env)) return ECHO_ERROR;
    return ping_once((uint64_t)network, address, n);
}
#endif
