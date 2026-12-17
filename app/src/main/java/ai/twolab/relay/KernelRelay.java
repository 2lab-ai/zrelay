package ai.twolab.relay;

import android.os.ParcelFileDescriptor;
import android.system.ErrnoException;
import android.system.Os;
import android.system.OsConstants;
import java.io.IOException;
import java.net.Socket;

/** Borrow connected sockets only. DNS, authorization and ownership stay in LocalProxy. */
final class KernelRelay implements LocalProxy.Pipe {
    private static native int transfer(int from, int to, int reader, int writer);
    private static native boolean supported();
    private static native int enter();
    private static native void leave(int state);
    private int guard = -1;

    static LocalProxy.Kernel available() {
        try {
            System.loadLibrary("zrelay");
            return supported() ? KernelRelay::new : null;
        } catch (LinkageError | SecurityException unavailable) {
            return null;
        }
    }

    private final ParcelFileDescriptor[] fds = new ParcelFileDescriptor[4];
    private final int from, to, reader, writer;

    KernelRelay(Socket source, Socket destination) throws IOException {
        // Android 11+ returns duplicates. Never detach or change the flags of
        // the original sockets, which still serve the opposite direction.
        boolean ready = false;
        try {
            fds[0] = ParcelFileDescriptor.fromSocket(source);
            fds[1] = ParcelFileDescriptor.fromSocket(destination);
            if (fds[0] == null || fds[1] == null) throw new IOException("Socket duplication failed");
            ParcelFileDescriptor[] pipe = ParcelFileDescriptor.createPipe();
            fds[2] = pipe[0];
            fds[3] = pipe[1];
            from = fds[0].getFd();
            to = fds[1].getFd();
            reader = fds[2].getFd();
            writer = fds[3].getFd();
            guard = enter();
            if (guard < 0) throw new IOException("Worker signal mask unavailable");
            ready = true;
        } finally {
            if (!ready) close();
        }
    }

    @Override public int move() {
        return transfer(from, to, reader, writer);
    }

    @Override public void cancel() {
        // Called under the session lock. Shutdown interrupts a blocked splice
        // on either end. The worker closes the descriptors after native return.
        for (int i = 0; i < 2; ++i) {
            try { Os.shutdown(fds[i].getFileDescriptor(), OsConstants.SHUT_RDWR); }
            catch (ErrnoException ignored) { /* already disconnected */ }
        }
    }

    @Override public void close() {
        // Only the pump thread closes its own pipe and restores its signal mask.
        if (guard >= 0) {
            leave(guard);
            guard = -1;
        }
        for (ParcelFileDescriptor fd : fds) {
            if (fd != null) try { fd.close(); } catch (IOException ignored) {}
        }
    }
}
