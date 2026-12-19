// Linux only. Run without arguments on either ISA. Benchmark only on native hardware.
#define _GNU_SOURCE
#include "pump.h"
#include "sigpipe.h"
#include <errno.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

#define CHECK(x) do { if (!(x)) { \
    fprintf(stderr, "pump_test.c:%d failed: %s (errno %d)\n", __LINE__, #x, errno); \
    exit(1); } } while (0)

enum { BLOCK = 65536, MIB = 1024*1024, RUNS = 8 };
struct flow {
    int tx, src, dst, rx, p[2];
    int splice, eof, result;
    size_t size;
    unsigned char *payload;
    double wall, cpu, relay_cpu;
    size_t batches;
    long voluntary_switches;
    int measure;
};

static void tcp(int *sender, int *receiver) {
    struct sockaddr_in a = { .sin_family = AF_INET, .sin_addr.s_addr = htonl(INADDR_LOOPBACK) };
    socklen_t len = sizeof(a);
    int listener = socket(AF_INET, SOCK_STREAM, 0), on = 1;
    CHECK(listener >= 0);
    CHECK(bind(listener, (struct sockaddr *)&a, len) == 0 && listen(listener, 1) == 0);
    CHECK(getsockname(listener, (struct sockaddr *)&a, &len) == 0);
    *sender = socket(AF_INET, SOCK_STREAM, 0);
    CHECK(*sender >= 0 && connect(*sender, (struct sockaddr *)&a, len) == 0);
    *receiver = accept(listener, NULL, NULL);
    CHECK(*receiver >= 0 && close(listener) == 0);
    CHECK(setsockopt(*sender, IPPROTO_TCP, TCP_NODELAY, &on, sizeof(on)) == 0);
}

static struct flow start(void) {
    struct flow f = {0};
    tcp(&f.tx, &f.src);
    tcp(&f.dst, &f.rx);
    CHECK(pipe(f.p) == 0);
    return f;
}

static void finish(struct flow *f) {
    int owned[] = {f->tx, f->src, f->dst, f->rx, f->p[0], f->p[1]};
    for (size_t i=0; i<sizeof(owned)/sizeof(owned[0]); i++) CHECK(close(owned[i]) == 0);
}

static void send_all(int fd, const unsigned char *bytes, size_t n) {
    while (n) {
        ssize_t w = write(fd, bytes, n > BLOCK ? BLOCK : n);
        CHECK(w > 0);
        bytes += w;
        n -= w;
    }
}

static double seconds(clockid_t clock) {
    struct timespec ts;
    CHECK(clock_gettime(clock, &ts) == 0);
    return ts.tv_sec + ts.tv_nsec * 1e-9;
}

static void *produce(void *arg) {
    struct flow *f = arg;
    f->cpu = seconds(CLOCK_PROCESS_CPUTIME_ID);
    f->wall = seconds(CLOCK_MONOTONIC);
    send_all(f->tx, f->payload, f->size);
    if (f->eof) CHECK(shutdown(f->tx, SHUT_WR) == 0);
    return NULL;
}

static int pump(struct flow *f) {
    return zr_pump(f->src, f->dst, f->p[0], f->p[1]);
}

#ifdef ZR_FAULT_TEST
// Test-only linker interception (-Wl,--wrap=splice). Both the C and ARM64
// implementations must retry interrupted calls and avoid replaying the prefix.
static int inject;
ssize_t __real_splice(int, loff_t *, int, loff_t *, size_t, unsigned);
ssize_t __wrap_splice(int a, loff_t *p, int b, loff_t *q, size_t n, unsigned flags) {
    if (inject) {
        switch (inject++) {
            case 1: case 3: errno = EINTR; return -1;
            case 2: break; // Read the whole batch into the pipe.
            case 4: n = 7; break;
            case 5: errno = EOPNOTSUPP; return -1;
            default: CHECK(0);
        }
    }
    return __real_splice(a, p, b, q, n, flags);
}

static void partial(void) {
    struct flow f = start();
    unsigned char data[] = "prefix|a suffix that must arrive exactly once";
    unsigned char out[sizeof(data)];
    send_all(f.tx, data, sizeof(data));
    CHECK(shutdown(f.tx, SHUT_WR) == 0);
    inject = 1;
    CHECK(pump(&f) == -(ZR_DRAINED_BASE + (int)sizeof(data)));
    CHECK(inject == 6);
    inject = 0;
    CHECK(pump(&f) == 0 && shutdown(f.dst, SHUT_WR) == 0);
    CHECK(recv(f.rx, out, sizeof(out), MSG_WAITALL) == (ssize_t)sizeof(out));
    CHECK(memcmp(data, out, sizeof(data)) == 0 && read(f.rx, out, 1) == 0);
    finish(&f);
    puts("zr_pump PASS: interrupted input/output, partial splice, exact fallback bytes and count");
}
#endif

static void *relay(void *arg) {
    struct flow *f = arg;
    unsigned char block[BLOCK];
    size_t total = 0, batches = 0;
    struct rusage before, after;
    double start_cpu = 0;
    if (f->measure) {
        CHECK(getrusage(RUSAGE_THREAD, &before) == 0);
        start_cpu = seconds(CLOCK_THREAD_CPUTIME_ID);
    }
    while (total < f->size) {
        int n;
        if (f->splice) {
            n = pump(f);
            // Neither a fallback nor a partial copy may masquerade as a splice timing.
            CHECK(n > 0 && n <= BLOCK);
        } else {
            n = (int)read(f->src, block, sizeof(block));
            CHECK(n > 0);
            send_all(f->dst, block, (size_t)n);
        }
        total += (size_t)n;
        ++batches;
    }
    if (f->measure) {
        f->relay_cpu = seconds(CLOCK_THREAD_CPUTIME_ID) - start_cpu;
        CHECK(getrusage(RUSAGE_THREAD, &after) == 0);
        f->voluntary_switches = after.ru_nvcsw - before.ru_nvcsw;
        CHECK(f->voluntary_switches >= 0 && f->relay_cpu >= 0);
    }
    f->batches = batches;
    CHECK(total == f->size);
    CHECK(batches >= (total + BLOCK - 1) / BLOCK && batches <= total);
    if (f->eof) {
        CHECK(pump(f) == 0);
        CHECK(shutdown(f->dst, SHUT_WR) == 0);
    }
    return NULL;
}

// The sender, relay and receiver run concurrently. Stop the timers before comparing bytes.
static void transfer(struct flow *f, unsigned char *out) {
    pthread_t producer, worker;
    CHECK(pthread_create(&worker, NULL, relay, f) == 0);
    CHECK(pthread_create(&producer, NULL, produce, f) == 0);
    size_t done = 0;
    while (done < f->size) {
        size_t left = f->size - done;
        ssize_t n = read(f->rx, out + done, left < BLOCK ? left : BLOCK);
        CHECK(n > 0);
        done += n;
    }
    double wall = seconds(CLOCK_MONOTONIC), cpu = seconds(CLOCK_PROCESS_CPUTIME_ID);
    if (f->eof) CHECK(read(f->rx, out, 1) == 0);
    CHECK(pthread_join(producer, NULL) == 0 && pthread_join(worker, NULL) == 0);
    f->wall = wall - f->wall;
    f->cpu = cpu - f->cpu;
    CHECK(memcmp(f->payload, out, done) == 0);
}

static void *once(void *arg) {
    struct flow *f = arg;
    f->result = pump(f);
    return NULL;
}

// Exercise blocking shutdown, not close(fd) racing with descriptor reuse.
static void cancelled(int pressure) {
    struct flow f = start();
    if (pressure) {
        int small = 4096;
        unsigned char data[BLOCK] = {0};
        CHECK(setsockopt(f.dst, SOL_SOCKET, SO_SNDBUF, &small, sizeof(small)) == 0);
        CHECK(setsockopt(f.rx, SOL_SOCKET, SO_RCVBUF, &small, sizeof(small)) == 0);
        // Wait for the send queue to stay full even after initial loopback ACKs.
        struct pollfd sink = { .fd = f.dst, .events = POLLOUT };
        do {
            while (send(f.dst, data, sizeof(data), MSG_DONTWAIT) > 0) {}
            CHECK(errno == EAGAIN);
        } while (poll(&sink, 1, 100) > 0);
        send_all(f.tx, data, sizeof(data));
    }
    pthread_t thread;
    CHECK(pthread_create(&thread, NULL, once, &f) == 0);
    if (pressure) {
        struct pollfd inflight = { .fd = f.p[0], .events = POLLIN };
        CHECK(poll(&inflight, 1, 2000) == 1 && (inflight.revents & POLLIN));
    }
    usleep(30000);
    CHECK(pthread_tryjoin_np(thread, NULL) == EBUSY);
    CHECK(shutdown(pressure ? f.dst : f.src, SHUT_RDWR) == 0);
    CHECK(pthread_join(thread, NULL) == 0);
    CHECK(f.result == (pressure ? ZR_TERMINAL : 0));
    finish(&f);
}

static void regression(void) {
    const size_t sizes[] = {0, 1, BLOCK-1, BLOCK, BLOCK+1, MIB+23};
    unsigned char *in = malloc(MIB+23), *out = malloc(MIB+23);
    CHECK(in && out);
    for (size_t i=0; i<MIB+23; ++i) in[i] = (unsigned char)(i ^ (i >> 11) ^ (i >> 17));
    for (size_t i=0; i<sizeof(sizes)/sizeof(sizes[0]); i++) {
        struct flow f = start();
        f.splice = f.eof = 1;
        f.size = sizes[i];
        f.payload = in;
        transfer(&f, out);
        finish(&f);
    }
    struct flow f = start();
    send_all(f.tx, in, 37);
    // Socket-to-socket splice is unsupported, so the input must remain intact.
    CHECK(zr_pump(f.src, f.dst, f.p[0], f.dst) == ZR_RESUME);
    CHECK(recv(f.src, out, 37, MSG_WAITALL) == 37 && memcmp(in, out, 37) == 0);
    finish(&f);
    free(in);
    free(out);
    cancelled(0);
    cancelled(1);
#ifdef ZR_FAULT_TEST
    partial();
#endif
    puts("zr_pump PASS: TCP payloads, EOF, untouched input, idle and blocked shutdown, FD ownership");
}

static int compare(const void *a, const void *b) {
    double x = *(const double *)a, y = *(const double *)b;
    return (x > y) - (x < y);
}

static double median(double v[RUNS]) {
    qsort(v, RUNS, sizeof(double), compare);
    return (v[RUNS/2-1] + v[RUNS/2]) / 2;
}

static void bench(void) {
    struct flow f = start();
    f.measure = 1;
    f.size = 64*MIB;
    f.payload = malloc(f.size);
    unsigned char *out = malloc(f.size);
    CHECK(f.payload && out);
    uint32_t x = 0x0131abc5;
    for (size_t i=0; i<f.size; i++) {
        x ^= x << 13; x ^= x >> 17; x ^= x << 5;
        f.payload[i] = (unsigned char)x;
    }
    double rates[2][RUNS], costs[2][RUNS], relay_costs[2][RUNS];
    double batches[2][RUNS], switches[2][RUNS];
    double mib = (double)f.size / MIB;
    printf("TCP loopback, same two TCP connections, 64 MiB, pipe %d bytes, 1 warmup + %d samples per path\n",
            fcntl(f.p[0], F_GETPIPE_SZ), RUNS);
    for (int i=0; i<=RUNS; i++) {
        for (int j=0; j<2; j++) {
            int k = (i+j)%2;
            f.splice = k;
            transfer(&f, out);
            if (!i) continue;
            rates[k][i-1] = mib/f.wall;
            costs[k][i-1] = 1000*f.cpu/mib;
            relay_costs[k][i-1] = 1000*f.relay_cpu/mib;
            batches[k][i-1] = f.batches/mib;
            switches[k][i-1] = f.voluntary_switches/mib;
            printf("%d %-5s %7.1f MiB/s  %.3f CPU ms/MiB\n",
                    i, k ? "pump" : "copy", rates[k][i-1], costs[k][i-1]);
        }
    }
    for (int k=0; k<2; k++) {
        printf("median %-5s %7.1f MiB/s  %.3f CPU ms/MiB (whole process)\n",
                k ? "pump" : "copy", median(rates[k]), median(costs[k]));
        // A batch can need several syscalls. A context switch is not a device wakeup.
        printf("relay  %-5s %.3f CPU ms/MiB  %.2f batches/MiB  %.2f voluntary switches/MiB\n",
                k ? "pump" : "copy", median(relay_costs[k]), median(batches[k]), median(switches[k]));
    }
    free(f.payload);
    free(out);
    finish(&f);
}

static void test_guard(void) {
    struct sigaction a;
    sigset_t pipe_mask, old, now;
    sigemptyset(&pipe_mask);
    sigaddset(&pipe_mask, SIGPIPE);
    CHECK(signal(SIGPIPE, SIG_DFL) != SIG_ERR);
    CHECK(pthread_sigmask(SIG_UNBLOCK, &pipe_mask, &old) == 0);
    int p[2];
    CHECK(pipe(p) == 0 && close(p[0]) == 0);
    int guard = zr_enter();
    CHECK(guard == (ZR_UNBLOCK | ZR_DRAIN));
    CHECK(write(p[1], "1", 1) == -1 && errno == EPIPE);
    CHECK(sigpending(&now) == 0 && sigismember(&now, SIGPIPE));
    zr_leave(guard);
    CHECK(sigaction(SIGPIPE, NULL, &a) == 0 && a.sa_handler == SIG_DFL);
    CHECK(pthread_sigmask(SIG_BLOCK, &pipe_mask, &now) == 0 && !sigismember(&now, SIGPIPE));
    CHECK(sigpending(&now) == 0 && !sigismember(&now, SIGPIPE));
    CHECK(write(p[1], "2", 1) == -1 && errno == EPIPE);
    guard = zr_enter();
    CHECK(guard == 0);
    zr_leave(guard);
    CHECK(sigpending(&now) == 0 && sigismember(&now, SIGPIPE));
    CHECK(pthread_sigmask(SIG_BLOCK, NULL, &now) == 0 && sigismember(&now, SIGPIPE));
    CHECK(sigtimedwait(&pipe_mask, NULL, &(struct timespec){0,0}) == SIGPIPE);
    CHECK(pthread_sigmask(SIG_SETMASK, &old, NULL) == 0 && close(p[1]) == 0);
    puts("PASS worker SIGPIPE, broken pipe, restoration, existing pending signal");
}

int main(int argc, char **argv) {
    test_guard();
    CHECK(signal(SIGPIPE, SIG_IGN) != SIG_ERR);
    alarm(30);
    if (argc == 1) regression();
    else if (argc == 2 && !strcmp(argv[1], "--bench")) bench();
    else { fprintf(stderr, "Usage: %s [--bench]\n", argv[0]); return 2; }
    return 0;
}
