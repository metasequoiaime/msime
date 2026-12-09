package app.msime.android.core;

import app.msime.android.JsonPolicy;
import java.util.LinkedHashMap;
import java.util.Map;

/** core-ipc 控制对象使用的有界 JSON 校验器，不依赖 Android 的 org.json 桩。 */
final class CoreJson {
    private CoreJson() {}

    static final class ObjectValue {
        final Map<String, String> fields;

        ObjectValue(Map<String, String> fields) {
            this.fields = fields;
        }
    }

    static void validate(String text) throws CoreClient.ProtocolException {
        new Parser(text).document();
    }

    static ObjectValue object(String text, boolean rejectDuplicateFields)
            throws CoreClient.ProtocolException {
        Parser parser = new Parser(text);
        parser.skipWhitespace();
        ObjectValue value = parser.object(rejectDuplicateFields);
        parser.skipWhitespace();
        if (!parser.atEnd()) throw parser.error("trailing JSON");
        return value;
    }

    static String strictString(String raw) throws CoreClient.ProtocolException {
        Parser parser = new Parser(raw);
        parser.skipWhitespace();
        String value = parser.string();
        parser.skipWhitespace();
        if (!parser.atEnd()) throw parser.error("string has trailing JSON");
        return value;
    }

    static Long strictLong(String raw) {
        if (raw == null || !raw.matches("-?(0|[1-9][0-9]*)")) return null;
        try {
            return Long.parseLong(raw);
        } catch (NumberFormatException error) {
            return null;
        }
    }

    static Integer strictInteger(String raw) {
        Long value = strictLong(raw);
        return value == null || value < Integer.MIN_VALUE || value > Integer.MAX_VALUE
            ? null : value.intValue();
    }

    static boolean isTrue(String raw) { return "true".equals(raw); }
    static boolean isFalse(String raw) { return "false".equals(raw); }

    static String quote(String value) { return JsonPolicy.quote(value); }

    private static final class Parser {
        private final String text;
        private int position;

        Parser(String text) {
            this.text = text == null ? "" : text;
        }

        void document() throws CoreClient.ProtocolException {
            skipWhitespace();
            value();
            skipWhitespace();
            if (!atEnd()) throw error("trailing JSON");
        }

        String value() throws CoreClient.ProtocolException {
            skipWhitespace();
            int start = position;
            if (atEnd()) throw error("JSON value is missing");
            char value = text.charAt(position);
            switch (value) {
                case '"' -> string();
                case '{' -> object(false);
                case '[' -> array();
                case 't' -> literal("true");
                case 'f' -> literal("false");
                case 'n' -> literal("null");
                default -> number();
            }
            return text.substring(start, position);
        }

        ObjectValue object(boolean rejectDuplicateFields) throws CoreClient.ProtocolException {
            expect('{');
            Map<String, String> fields = new LinkedHashMap<>();
            skipWhitespace();
            if (consume('}')) return new ObjectValue(fields);
            while (true) {
                skipWhitespace();
                if (atEnd() || text.charAt(position) != '"') throw error("object key is missing");
                String key = string();
                if (rejectDuplicateFields && fields.containsKey(key)) {
                    throw error("duplicate object field");
                }
                skipWhitespace();
                expect(':');
                String raw = value();
                fields.put(key, raw);
                skipWhitespace();
                if (consume('}')) return new ObjectValue(fields);
                expect(',');
            }
        }

        void array() throws CoreClient.ProtocolException {
            expect('[');
            skipWhitespace();
            if (consume(']')) return;
            while (true) {
                value();
                skipWhitespace();
                if (consume(']')) return;
                expect(',');
            }
        }

        String string() throws CoreClient.ProtocolException {
            expect('"');
            StringBuilder result = new StringBuilder();
            while (!atEnd()) {
                char value = text.charAt(position++);
                if (value == '"') return result.toString();
                if (value < 0x20) throw error("control character in string");
                if (value != '\\') {
                    result.append(value);
                    continue;
                }
                if (atEnd()) throw error("unfinished string escape");
                char escaped = text.charAt(position++);
                switch (escaped) {
                    case '"', '\\', '/' -> result.append(escaped);
                    case 'b' -> result.append('\b');
                    case 'f' -> result.append('\f');
                    case 'n' -> result.append('\n');
                    case 'r' -> result.append('\r');
                    case 't' -> result.append('\t');
                    case 'u' -> result.append((char) hexQuad());
                    default -> throw error("invalid string escape");
                }
            }
            throw error("unfinished string");
        }

        private int hexQuad() throws CoreClient.ProtocolException {
            if (position + 4 > text.length()) throw error("short unicode escape");
            int value = 0;
            for (int i = 0; i < 4; i++) {
                int digit = Character.digit(text.charAt(position++), 16);
                if (digit < 0) throw error("invalid unicode escape");
                value = (value << 4) | digit;
            }
            return value;
        }

        private void number() throws CoreClient.ProtocolException {
            int start = position;
            consume('-');
            if (consume('0')) {
                if (!atEnd() && Character.isDigit(text.charAt(position))) throw error("leading zero");
            } else {
                if (atEnd() || !isDigitOneToNine(text.charAt(position))) throw error("invalid number");
                while (!atEnd() && Character.isDigit(text.charAt(position))) position++;
            }
            if (consume('.')) {
                if (atEnd() || !Character.isDigit(text.charAt(position))) throw error("invalid fraction");
                while (!atEnd() && Character.isDigit(text.charAt(position))) position++;
            }
            if (!atEnd() && (text.charAt(position) == 'e' || text.charAt(position) == 'E')) {
                position++;
                if (!atEnd() && (text.charAt(position) == '+' || text.charAt(position) == '-')) position++;
                if (atEnd() || !Character.isDigit(text.charAt(position))) throw error("invalid exponent");
                while (!atEnd() && Character.isDigit(text.charAt(position))) position++;
            }
            if (start == position) throw error("invalid JSON value");
        }

        private void literal(String literal) throws CoreClient.ProtocolException {
            if (!text.startsWith(literal, position)) throw error("invalid literal");
            position += literal.length();
        }

        private void expect(char expected) throws CoreClient.ProtocolException {
            skipWhitespace();
            if (atEnd() || text.charAt(position) != expected) throw error("expected '" + expected + "'");
            position++;
        }

        private boolean consume(char expected) {
            if (!atEnd() && text.charAt(position) == expected) {
                position++;
                return true;
            }
            return false;
        }

        void skipWhitespace() {
            while (!atEnd()) {
                char value = text.charAt(position);
                if (value != ' ' && value != '\t' && value != '\n' && value != '\r') return;
                position++;
            }
        }

        boolean atEnd() { return position >= text.length(); }

        private static boolean isDigitOneToNine(char value) {
            return value >= '1' && value <= '9';
        }

        CoreClient.ProtocolException error(String message) {
            return new CoreClient.ProtocolException("core ipc: " + message + " at " + position);
        }
    }
}
