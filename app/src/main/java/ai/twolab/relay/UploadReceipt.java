package ai.twolab.relay;

import android.os.ParcelFileDescriptor;
import java.io.IOException;
import java.net.Socket;

/** What the kernel knows about a TCP upload. The connection stays with its owner. */
final class UploadReceipt implements UploadPace.Receipt {
    /** Twice the bytes that the other end confirmed, plus one if some are missing. Less than zero if that is unknown. */
    private static native long confirmed(int socket);

    private static final boolean AVAILABLE = load();
    private final ParcelFileDescriptor socket;
    private boolean all;

    private UploadReceipt(ParcelFileDescriptor socket) { this.socket = socket; }

    private static boolean load() {
        try {
            System.loadLibrary("zrelay");
            return true;
        } catch (LinkageError | SecurityException unavailable) {
            return false;
        }
    }

    static UploadPace.Receipt of(Socket upload) {
        if (!AVAILABLE) return null;
        try {
            // Android 11 and later return a duplicate.
            ParcelFileDescriptor copy = ParcelFileDescriptor.fromSocket(upload);
            return copy == null ? null : new UploadReceipt(copy);
        } catch (RuntimeException ended) {
            return null;
        }
    }

    @Override public long bytes() {
        long n = confirmed(socket.getFd());
        if (n < 0) return -1;
        all = (n & 1) == 0;
        return n >> 1;
    }

    @Override public boolean all() { return all; }

    @Override public void close() {
        try { socket.close(); } catch (IOException ignored) { }
    }
}
