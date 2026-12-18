// Include the implementation to exercise its private reply validator and deadline.
#include "echo.c"
#include <assert.h>
#include <pthread.h>
#include <stdio.h>

#ifdef ZR_FAULT_TEST
// Fail only the identifier lookup after the request has left the socket.
static int fail_lookup = -1;
int __real_getsockname(int, struct sockaddr *, socklen_t *);
int __wrap_getsockname(int fd, struct sockaddr *addr, socklen_t *len) {
    if (fd == fail_lookup) {
        errno = EIO;
        return -1;
    }
    return __real_getsockname(fd, addr, len);
}
#endif

static void validate(int family) {
    union endpoint dest = {0}, wrong = {0};
    dest.sa.sa_family = wrong.sa.sa_family = family;
    if (family == AF_INET) dest.v4.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    else dest.v6.sin6_addr = in6addr_loopback;
    uint8_t request[ECHO_SIZE] = {0}, reply[ECHO_SIZE] = {0};
    uint16_t id = htons(1234);
    reply[0] = family == AF_INET ? 0 : 129;
    memcpy(reply + 4, &id, 2);
    assert(matches(&dest, &dest, request, id, reply, ECHO_SIZE));
    assert(!matches(&dest, &wrong, request, id, reply, ECHO_SIZE));
    assert(!matches(&dest, &dest, request, id, reply, ECHO_SIZE - 1));
    assert(!matches(&dest, &dest, request, id, reply, ECHO_SIZE + 1));
    for (int i = 0; i < ECHO_SIZE; i++) {
        if (i == 2 || i == 3) continue; // Checksums are verified by the kernel.
        reply[i] ^= 1;
        assert(!matches(&dest, &dest, request, id, reply, ECHO_SIZE));
        reply[i] ^= 1;
    }
}

static void *respond(void *arg) {
    int fd = *(int *)arg;
    struct sockaddr_in peer;
    socklen_t len = sizeof(peer);
    uint8_t packet[ECHO_SIZE];
    struct pollfd p = {.fd = fd, .events = POLLIN};
    assert(poll(&p, 1, 1000) == 1);
    assert(recvfrom(fd, packet, ECHO_SIZE, 0, (struct sockaddr *)&peer, &len) == ECHO_SIZE);
    assert(packet[0] == 8 && packet[1] == 0);
    packet[0] = 0;
    memcpy(packet + 4, &peer.sin_port, 2);
    for (int i = 0; i < 2; i++) {
        packet[8] ^= 1; // Send a mismatched reply before the matching one.
        assert(sendto(fd, packet, ECHO_SIZE, 0, (struct sockaddr *)&peer, len) == ECHO_SIZE);
    }
    return NULL;
}

// A UDP fixture can check the request/reply loop even if the host denies ping sockets.
static void fixture(void) {
    int server = socket(AF_INET, SOCK_DGRAM, 0);
    int client = socket(AF_INET, SOCK_DGRAM | SOCK_NONBLOCK, 0);
    assert(server >= 0 && client >= 0);
    union endpoint dest = {.v4 = {.sin_family = AF_INET, .sin_addr.s_addr = htonl(INADDR_LOOPBACK)}};
    socklen_t len = sizeof(dest.v4);
    assert(bind(server, &dest.sa, len) == 0 && getsockname(server, &dest.sa, &len) == 0);
    pthread_t thread;
    assert(pthread_create(&thread, NULL, respond, &server) == 0);
    assert(exchange(client, &dest, 1000) >= 0);
    assert(pthread_join(thread, NULL) == 0);
#ifdef ZR_FAULT_TEST
    assert(exchange(-1, &dest, 1000) == ECHO_ERROR);
    fail_lookup = client;
    assert(exchange(client, &dest, 1000) == -3);
    fail_lookup = -1;
    uint8_t sent[ECHO_SIZE];
    assert(recv(server, sent, sizeof(sent), MSG_DONTWAIT) == ECHO_SIZE);
#endif
    assert(exchange(client, &dest, 30) == ECHO_TIMEOUT);
    close(server);
    close(client);
    puts("Echo validator, datagram fixture and deadline PASS");
}

static void loopback(int family) {
    const uint8_t v4[] = {127, 0, 0, 1};
    int v6 = family == AF_INET6;
    int64_t result = ping_once(0, v6 ? in6addr_loopback.s6_addr : v4, v6 ? 16 : 4);
    if (result == ECHO_ERROR && (errno == EACCES || errno == EPERM ||
            errno == EAFNOSUPPORT || errno == EPROTONOSUPPORT || errno == ENETUNREACH)) {
        printf("ICMPv%d loopback skipped: %s\n", v6 ? 6 : 4, strerror(errno));
        return;
    }
    assert(result >= 0);
    printf("ICMPv%d real loopback PASS (%lld us)\n", v6 ? 6 : 4, (long long)result);
}

int main(void) {
    validate(AF_INET);
    validate(AF_INET6);
    fixture();
    loopback(AF_INET);
    loopback(AF_INET6);
}
