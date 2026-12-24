#include "receipt.h"

#include <linux/tcp.h>
#include <netinet/in.h>
#include <stddef.h>
#include <string.h>
#include <sys/socket.h>
#ifdef __ANDROID__
#include <jni.h>
#endif

int64_t zr_confirmed(int socket) {
    struct tcp_info info;
    socklen_t size = sizeof(info);
    memset(&info, 0, sizeof(info));
    /* An older kernel fills in less. The last field needs Linux 4.6. */
    if (getsockopt(socket, IPPROTO_TCP, TCP_INFO, &info, &size) != 0 ||
            (size_t)size < offsetof(struct tcp_info, tcpi_notsent_bytes) + sizeof(info.tcpi_notsent_bytes))
        return -1;
    return (int64_t)(info.tcpi_bytes_acked << 2) | (info.tcpi_notsent_bytes != 0 ? 2 : 0) |
           (info.tcpi_unacked != 0 || info.tcpi_notsent_bytes != 0);
}

#ifdef __ANDROID__
JNIEXPORT jlong JNICALL
Java_ai_twolab_relay_UploadReceipt_confirmed(JNIEnv *env, jclass cls, jint socket) {
    (void)env;
    (void)cls;
    return zr_confirmed(socket);
}
#endif
