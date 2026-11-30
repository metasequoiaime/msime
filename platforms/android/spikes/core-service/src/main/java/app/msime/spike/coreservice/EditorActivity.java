package app.msime.spike.coreservice;

import android.app.Activity;
import android.os.Bundle;
import android.text.InputType;
import android.view.Gravity;
import android.widget.EditText;

/** The typing target: one multi-line field that takes focus and asks for the keyboard. Shared by the product and spike runs. */
public final class EditorActivity extends Activity {
    private EditText field;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        field = new EditText(this);
        field.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE);
        field.setGravity(Gravity.TOP);
        field.setTextSize(16);
        setContentView(field);
        field.requestFocus();
    }

    @Override
    protected void onResume() {
        super.onResume();
        // Long runs would otherwise grow the field without bound and add the text layout to every measurement.
        if (field.length() > 2000) {
            field.setText("");
        }
    }
}
