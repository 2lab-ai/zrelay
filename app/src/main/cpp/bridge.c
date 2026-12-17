#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include "pump.h"
#include "sigpipe.h"
#include <jni.h>

/* splice() has no MSG_NOSIGNAL flag. Do not change process-wide signal policy. */
JNIEXPORT jboolean JNICALL
Java_ai_twolab_relay_KernelRelay_supported(JNIEnv *env, jclass cls) {
    (void)env;
    (void)cls;
    sigset_t current;
    return pthread_sigmask(SIG_BLOCK, NULL, &current) == 0 ? JNI_TRUE : JNI_FALSE;
}

JNIEXPORT jint JNICALL
Java_ai_twolab_relay_KernelRelay_enter(JNIEnv *env, jclass cls) {
    (void)env;
    (void)cls;
    return zr_enter();
}

JNIEXPORT void JNICALL
Java_ai_twolab_relay_KernelRelay_leave(JNIEnv *env, jclass cls, jint state) {
    (void)env;
    (void)cls;
    zr_leave(state);
}

JNIEXPORT jint JNICALL
Java_ai_twolab_relay_KernelRelay_transfer(JNIEnv *env, jclass cls,
                                          jint src, jint dst, jint reader, jint writer) {
    (void)env;
    (void)cls;
    return zr_pump(src, dst, reader, writer);
}
