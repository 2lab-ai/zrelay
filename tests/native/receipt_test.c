/* A loopback upload whose reader stops and goes on. */
#include "receipt.h"

#include <arpa/inet.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

#define CHECK(x) do { if (!(x)) { fprintf(stderr, "%s:%d: %s\n", __FILE__, __LINE__, #x); exit(1); } } while (0)

static void pause_ms(long ms) {
    struct timespec t = {ms / 1000, ms % 1000 * 1000000};
    nanosleep(&t, NULL);
}

int main(void) {
    struct sockaddr_in a = {.sin_family = AF_INET, .sin_addr.s_addr = htonl(INADDR_LOOPBACK)};
    socklen_t len = sizeof(a);
    int l = socket(AF_INET, SOCK_STREAM, 0), small = 8192;
    CHECK(l >= 0 && !setsockopt(l, SOL_SOCKET, SO_RCVBUF, &small, sizeof(small)));
    CHECK(!bind(l, (struct sockaddr *)&a, len) && !listen(l, 1) && !getsockname(l, (struct sockaddr *)&a, &len));
    int c = socket(AF_INET, SOCK_STREAM, 0);
    CHECK(c >= 0 && !connect(c, (struct sockaddr *)&a, len));
    int s = accept(l, NULL, NULL);
    CHECK(s >= 0 && !fcntl(c, F_SETFL, O_NONBLOCK));

    static char data[4096];
    long wrote = 0, got = 0;
    for (ssize_t n; (n = write(c, data, sizeof(data))) > 0; ) wrote += n;
    pause_ms(200);
    int64_t first = zr_confirmed(c);
    CHECK(first > 0 && (first & 3) == 3 && (first >> 2) < wrote);

    CHECK(!fcntl(s, F_SETFL, O_NONBLOCK));
    for (int i = 0; got < wrote && i < 5000; i++) {
        ssize_t n = read(s, data, sizeof(data));
        if (n > 0) got += n; else pause_ms(1);
    }
    pause_ms(200);
    int64_t last = zr_confirmed(c);
    /* The kernel may count the first packet of the connection. */
    CHECK(got == wrote && !(last & 3) && (last >> 2) - wrote <= 1 && (last >> 2) >= wrote);

    /* A copy sees the same, and a closed socket nothing. */
    int copy = dup(c);
    CHECK(zr_confirmed(copy) == last && !close(copy) && zr_confirmed(copy) == -1);
    CHECK(zr_confirmed(0) == -1);
    printf("Receipt PASS: %ld bytes, %lld confirmed while the reader stopped\n", wrote, (long long)(first >> 2));
    return 0;
}
