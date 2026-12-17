#define _GNU_SOURCE
#include <jni.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/socket.h>

/* No changes to the file status flags of either socket. */
JNIEXPORT jboolean JNICALL Java_ai_twolab_relay_KernelRelay_borrow(
    JNIEnv *env, jclass cls, jint src, jint dst, jintArray handles) {
    (void)cls;
    int f[4] = {-1, -1, -1, -1};
    if ((*env)->GetArrayLength(env, handles) != 4) return JNI_FALSE;
    f[0] = fcntl(src, F_DUPFD_CLOEXEC, 0);
    f[1] = fcntl(dst, F_DUPFD_CLOEXEC, 0);
    if (f[0] >= 0 && f[1] >= 0 && pipe2(f+2, O_CLOEXEC) == 0) {
        (*env)->SetIntArrayRegion(env, handles, 0, 4, f);
        if (!(*env)->ExceptionCheck(env)) return JNI_TRUE;
    }
    for (int i=0; i<4; ++i) if (f[i] >= 0) close(f[i]);
    return JNI_FALSE;
}

JNIEXPORT void JNICALL Java_ai_twolab_relay_KernelRelay_stop(
    JNIEnv *env, jclass cls, jint src, jint dst) {
    (void)env; (void)cls;
    shutdown(src, SHUT_RDWR);
    shutdown(dst, SHUT_RDWR);
}

JNIEXPORT void JNICALL Java_ai_twolab_relay_KernelRelay_release(
    JNIEnv *env, jclass cls, jint src, jint dst, jint r, jint w) {
    (void)env; (void)cls;
    close(r); close(w); close(src); close(dst);
}
