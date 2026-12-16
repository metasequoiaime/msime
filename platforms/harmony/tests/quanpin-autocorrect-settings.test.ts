import {
  QuanpinAutocorrectBridge,
  QuanpinAutocorrectKey,
  QuanpinAutocorrectSettings,
  QuanpinAutocorrectValues,
} from "../entry/src/main/ets/keyboard/settings/QuanpinAutocorrectSettings";

function check(condition: boolean, message: string): void {
  if (!condition) throw new Error(message);
}

class Bridge implements QuanpinAutocorrectBridge {
  revision = 1;
  successfulWrites = 0;
  attemptedWrites = 0;
  unavailable = false;
  fail = "";
  stored: Partial<QuanpinAutocorrectValues> = {
    autocorrect_neighbor: false,
    autocorrect_transposition: false,
  };
  effective: QuanpinAutocorrectValues = {
    autocorrect_neighbor: false,
    autocorrect_transposition: false,
    autocorrect_missing: false,
    autocorrect_extra: false,
  };
  planned: Partial<QuanpinAutocorrectValues> = {};
  afterSave: QuanpinAutocorrectValues = { ...this.effective };
  afterConflict: Partial<QuanpinAutocorrectValues> = {};
  unrelated = "initial";

  loadPreferences(): string {
    return this.unavailable ? '{"ok":false,"error":"storage"}' : JSON.stringify({
      ok: true,
      value: {
        format_version: 1,
        revision: this.revision,
        preferences: { quanpin: this.stored, unrelated: this.unrelated },
      },
    });
  }

  plan(input: string): string {
    const request = JSON.parse(input) as {
      quanpin: Partial<QuanpinAutocorrectValues>, edit?: { key: QuanpinAutocorrectKey, enabled: boolean }
    };
    check(JSON.stringify(request.quanpin) === JSON.stringify(this.stored), "必须读取本次最新的全拼对象");
    if (request.edit !== undefined) {
      check(request.edit.enabled === this.planned[request.edit.key], "发给共享规则的修改值不对");
    }
    return JSON.stringify({ ok: true, value: { effective: this.effective, patch: request.edit ? this.planned : {} } });
  }

  savePreferences(revision: number, input: string): string {
    this.attemptedWrites++;
    const snapshot = JSON.parse(input);
    check(revision === this.revision && snapshot.revision === revision, "写入需保留读到的修订号");
    check(snapshot.preferences.unrelated === this.unrelated, "改一项不覆盖文档里的其他设置");
    const intended = { ...this.stored, ...this.planned };
    for (const key of Object.keys(intended) as QuanpinAutocorrectKey[]) {
      check(intended[key] === snapshot.preferences.quanpin[key], `写入应保留同组字段 ${key}`);
    }
    if (this.fail === "conflict") {
      this.revision++;
      this.stored = { ...this.stored, ...this.afterConflict };
      this.effective = { ...this.effective, ...this.afterConflict };
      return '{"ok":false,"error":"conflict"}';
    }
    if (this.fail === "storage") return '{"ok":false,"error":"storage"}';
    this.revision++;
    this.stored = snapshot.preferences.quanpin;
    this.effective = this.afterSave;
    this.successfulWrites++;
    return this.loadPreferences();
  }
}

const bridge = new Bridge();
const model = new QuanpinAutocorrectSettings(bridge);
model.load();
check(model.values?.autocorrect_missing === false && bridge.attemptedWrites === 0,
  "读取旧文档时展示有效值，不写出缺失字段");

bridge.revision = 5;
bridge.unrelated = "concurrent edit before tapping";
bridge.planned = { autocorrect_neighbor: true, autocorrect_missing: false, autocorrect_extra: false };
bridge.afterSave = { ...bridge.effective, autocorrect_neighbor: true };
model.set("autocorrect_neighbor", true);
check(bridge.successfulWrites === 1 && model.values?.autocorrect_neighbor === true &&
  model.values?.autocorrect_missing === false && model.values?.autocorrect_extra === false, "采用共享补丁保留继承值");

bridge.planned = { autocorrect_missing: true };
bridge.afterSave = { ...bridge.effective, autocorrect_missing: true };
model.set("autocorrect_missing", true);
const reopened = new QuanpinAutocorrectSettings(bridge);
reopened.load();
check(reopened.values?.autocorrect_missing === true && reopened.values?.autocorrect_extra === false,
  "退出后重开仍保留漏打、多打的独立选择");

bridge.fail = "conflict";
bridge.planned = { autocorrect_missing: false };
bridge.afterConflict = { autocorrect_extra: true };
const beforeConflict = bridge.attemptedWrites;
model.set("autocorrect_missing", false);
check(bridge.attemptedWrites === beforeConflict + 1 && model.message === "conflict" &&
  model.values?.autocorrect_missing === true && model.values?.autocorrect_extra === true,
  "冲突只回读，并发写入的多打字段可见");

bridge.fail = "storage";
bridge.planned = { autocorrect_missing: false };
model.set("autocorrect_missing", false);
check(model.message === "save" && model.values?.autocorrect_missing === true, "保存失败后展示落盘状态");

bridge.unavailable = true;
model.load();
const writes = bridge.attemptedWrites;
model.set("autocorrect_neighbor", false);
check(model.message === "read" && model.values === undefined && bridge.attemptedWrites === writes,
  "读取失败后禁用保存");
console.log("Harmony 原生设置桥：旧值、独立存储、重开、冲突、读取与写盘失败均通过");
