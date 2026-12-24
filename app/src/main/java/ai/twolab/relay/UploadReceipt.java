package ai.twolab.relay;

import android.os.ParcelFileDescriptor;
import java.io.IOException;
import java.net.Socket;

/** What the kernel knows about a TCP upload. The connection stays with its owner. */
final class UploadReceipt implements UploadPace.Receipt {
    /**
     * Four times the bytes that the other end confirmed, plus one if some are missing,
     * plus two if some did not even leave. Less than zero if that is unknown.
     */
    private static native long confirmed(int socket);

    private static final boolean AVAILABLE = load();
    private final ParcelFileDescriptor socket;
    private boolean all, waits;

    private UploadReceipt(ParcelFileDescriptor socket) { this.socket = socket; }

    private static boolean load() {
        try {
            System.loadLibrary("zrelay");
            confirmed(-1); // Fails here if the library has no such function.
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
        waits = (n & 2) != 0;
        return n >> 2;
    }

    @Override public boolean all() { return all; }

    @Override public boolean waits() { return waits; }

    @Override public void close() {
        try { socket.close(); } catch (IOException ignored) { }
    }
}
