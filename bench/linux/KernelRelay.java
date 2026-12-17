package ai.twolab.relay;

import java.io.FileDescriptor;
import java.io.IOException;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.net.Socket;
import java.net.SocketImpl;

/** Linux OpenJDK 21 benchmark adapter only. Android uses ParcelFileDescriptor instead. */
final class KernelRelay implements LocalProxy.Pipe {
    private static native int transfer(int src, int dst, int reader, int writer);
    private static native boolean supported();
    private static native int enter();
    private static native void leave(int state);
    private final int guard;
    private static native boolean borrow(int src, int dst, int[] handles);
    private static native void stop(int src, int dst);
    private static native void release(int src, int dst, int reader, int writer);
    private static final Field IMPL;
    private static final Method FILE;
    private static final Field FD;

    static {
        try {
            IMPL = Socket.class.getDeclaredField("impl");
            FILE = SocketImpl.class.getDeclaredMethod("getFileDescriptor");
            FD = FileDescriptor.class.getDeclaredField("fd");
            IMPL.setAccessible(true);
            FILE.setAccessible(true);
            FD.setAccessible(true);
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    static LocalProxy.Kernel available() {
        System.loadLibrary("zrelay");
        return supported() ? KernelRelay::new : null;
    }

    private static int handle(Socket s) throws IOException {
        if (s.isClosed() || !s.isConnected() || !s.getInetAddress().isLoopbackAddress())
            throw new IOException("Fixture sockets must be connected on loopback.");
        try {
            return FD.getInt(FILE.invoke(IMPL.get(s)));
        } catch (ReflectiveOperationException ex) {
            throw new IOException(ex);
        }
    }

    private final int[] handles = new int[4];
    private boolean closed;

    private KernelRelay(Socket source, Socket destination) throws IOException {
        if (!borrow(handle(source), handle(destination), handles))
            throw new IOException("Could not obtain descriptors for benchmark.");
        guard = enter();
        if (guard < 0) {
            release(handles[0], handles[1], handles[2], handles[3]);
            throw new IOException("Failed to protect the benchmark worker");
        }
    }

    public int move() { return transfer(handles[0], handles[1], handles[2], handles[3]); }
    public synchronized void cancel() {
        if (!closed) stop(handles[0], handles[1]);
    }
    public synchronized void close() {
        if (closed) return;
        closed = true;
        leave(guard);
        release(handles[0], handles[1], handles[2], handles[3]);
    }
}
