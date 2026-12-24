package ai.twolab.relay;

import java.io.IOException;
import java.nio.ByteBuffer;

/** Network-order frames. No address or stream state is shared across carriers. */
final class MuxProtocol {
    static final int OPEN_TCP = 1, OPEN_UDP = 2, READY = 3, DATA = 4;
    static final int FIN = 5, RESET = 6, BUSY = 7, WINDOW = 8;
    static final int OPEN_UDP_SOURCE = 9;
    static final int LARGE = 10;            // The laptop takes more credit than CREDIT.
    static final int ASK = 11, ANSWER = 12; // Either side answers at once with the same ID.
    static final int HEADER = 7, TCP_SIZE = 16384, UDP_SIZE = 65507;
    static final int CREDIT = 65536;           // of a new stream, and of every stream without LARGE
    static final int CREDIT_MOST = 4 << 20;    // of a fast stream

    private MuxProtocol() {}

    static ByteBuffer frame(int type, int id, int length) {
        ByteBuffer b = ByteBuffer.allocate(HEADER + length);
        b.put((byte) type).putInt(id).putShort((short) length);
        return b;
    }

    // Validate the complete header before allocating or queuing any application data.
    static void check(int type, int id, int length) throws IOException {
        if (id <= 0) throw new IOException("Invalid stream ID");
        switch (type) {
            case OPEN_TCP:
            case OPEN_UDP:
                if (length == 6 || length == 18) return;
                break;
            case OPEN_UDP_SOURCE:
                if (length == 8 || length == 20) return;
                break;
            case DATA:
                if (length <= UDP_SIZE) return;
                break;
            case FIN:
            case RESET:
            case LARGE:
            case ASK:
            case ANSWER:
                if (length == 0) return;
                break;
            case WINDOW:
                if (length == 4) return;
                break;
            default:
                break;
        }
        throw new IOException("Invalid client frame");
    }
}
