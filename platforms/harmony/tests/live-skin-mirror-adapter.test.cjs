// 在合成皮肤目录上执行镜像发布、导入与真实会话轮询。
const assert = require('node:assert/strict');
const { randomUUID } = require('node:crypto');
const fs = require('node:fs');
const { stripTypeScriptTypes } = require('node:module');
const path = require('node:path');
const vm = require('node:vm');

const repo = path.resolve(__dirname, '../../..');
const source = path.join(repo, 'platforms/harmony/entry/src/main/ets/keyboard');
const compiled = path.join(repo, 'target/harmony-tests/entry/src/main/ets/keyboard');
const mirrorPolicy = require(path.join(compiled, 'SharedStateMirrorPolicy.js'));
const { SharedStateSyncPolicy } = require(path.join(compiled, 'input/SharedStateSyncPolicy.js'));
const { UserWordsMirrorPolicy } = require(path.join(compiled, 'UserWordsMirrorPolicy.js'));

function read(name) {
  return fs.readFileSync(path.join(source, name), 'utf8');
}

function methods(sourceText, names) {
  return names.map((name) => {
    const match = sourceText.match(new RegExp(`^  (?:private |static )?${name}\\([^]*?^  }`, 'm'));
    assert.ok(match, `找不到会话方法 ${name}`);
    return match[0];
  }).join('\n');
}

const mirrorSource = read('SharedStateMirror.ets')
  .replace(/^import [^]*? from ['"][^'"]+['"];$/gm, '')
  .replace(/^export /gm, '');
const program = `
${mirrorSource}
class SharedStateSync {
  ${methods(read('SharedStateSync.ets'), ['keyboardSync', 'keyboardLiveSettingsPending'])}
}
class KeyboardSession {
  ${methods(read('KeyboardSession.ets'), ['syncSharedState', 'pollSharedPreferences'])}
}
`;

let missingSharedSkin = false;
let userWordsMark = 'words-old';
const systemFs = {
  accessSync: fs.existsSync,
  listFileSync: fs.readdirSync,
  mkdirSync: (file, recursive) => fs.mkdirSync(file, { recursive }),
  lstatSync(file) {
    const stat = fs.lstatSync(file, { bigint: true });
    return {
      ino: stat.ino, size: Number(stat.size), mtime: Number(stat.mtimeNs / 1_000_000_000n), mtimeNs: stat.mtimeNs,
      isFile: () => stat.isFile(), isDirectory: () => stat.isDirectory(), isSymbolicLink: () => stat.isSymbolicLink(),
    };
  },
  OpenMode: {
    CREATE: fs.constants.O_CREAT, WRITE_ONLY: fs.constants.O_WRONLY, TRUNC: fs.constants.O_TRUNC,
  },
  openSync: (file, flags) => ({ fd: fs.openSync(file, flags) }),
  closeSync: (file) => fs.closeSync(file.fd),
  writeSync: fs.writeSync,
  renameSync: fs.renameSync,
  unlinkSync: fs.unlinkSync,
  readTextSync: (file) => fs.readFileSync(file, 'utf8'),
};
const removeDirectory = (directory) => fs.rmSync(directory, { recursive: true, force: true });
const { Mirror, Session } = vm.runInNewContext(
  `${stripTypeScriptTypes(program)}; ({ Mirror: SharedStateMirror, Session: KeyboardSession })`,
  {
    ...mirrorPolicy, SharedStateSyncPolicy, UserWordsMirrorPolicy,
    fs: systemFs, util: { generateRandomUUID: () => randomUUID() }, FileCopy: { copy: fs.copyFileSync },
    StagedResources: {
      removeDirectory,
      replaceDirectory(staging, destination) {
        removeDirectory(destination);
        fs.renameSync(staging, destination);
      },
    },
    KeyboardFormFactor: { isDesktop: () => true },
    describeError: String,
    KeyboardLog: {
      info() {},
      error(message) {
        if (!missingSharedSkin) assert.fail(message);
      },
    },
    SharedDictionaryResources: { removePrivateCopies() {} },
    UserWordsMirror: { fileMark: () => userWordsMark },
  },
);

function writeSkin(file, bytes, time) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, bytes);
  fs.utimesSync(file, time, time);
}

function checkLifecycle(directory) {
  const group = path.join(directory, 'group');
  const publisher = new Mirror(group, path.join(directory, 'settings'));
  const receiver = new Mirror(group, path.join(directory, 'keyboard'));
  const entries = [mirrorPolicy.SETTINGS_ENTRIES.find(({ name }) => name === 'skins')];
  const [skins] = entries;
  const publisherFile = path.join(publisher.localPath(skins), 'sample', 'background.png');
  const receiverFile = path.join(receiver.localPath(skins), 'sample', 'background.png');
  const sharedPath = publisher.publishedFile('settings', skins);
  const keyboard = new Session();
  let redraws = 0;
  let composing = false;
  let dictionaryDrains = 0;
  const initialTime = 1700000000.125;
  const revisedTime = 1700000000.375;
  const preview = () => fs.existsSync(receiverFile) ? fs.readFileSync(receiverFile, 'utf8') : null;
  const publish = (time) => Array.from(publisher.publish('settings', entries, [], time));
  let shown;
  Object.assign(keyboard, {
    sharedMirror: receiver,
    stateDirectory: path.join(directory, 'keyboard', 'state'),
    sharedFullMode: () => false,
    composing: () => composing,
    localMode: 'none',
    userWordsDue: false,
    userWordsMergedMark: userWordsMark,
    personalDictionarySettled: true,
    schedulePersonalDictionaryDrain: () => dictionaryDrains++,
    reloadChangedPreferences: () => assert.fail('只改皮肤时不应重建会话'),
    reloadReplacedSkinPackages() {
      const current = preview();
      const changed = shown !== current;
      shown = current;
      return changed;
    },
    onViewPreferencesReloaded: () => redraws++,
  });

  writeSkin(publisherFile, 'skin-old', initialTime);
  const firstStat = systemFs.lstatSync(publisherFile);
  assert.deepEqual(publish(1), ['skins']);
  keyboard.syncSharedState();
  shown = preview();
  assert.equal(shown, 'skin-old');

  writeSkin(publisherFile, 'skin-new', revisedTime);
  const newStat = systemFs.lstatSync(publisherFile);
  assert.equal(newStat.mtime, firstStat.mtime);
  assert.equal(newStat.size, firstStat.size);
  assert.notEqual(newStat.mtimeNs, firstStat.mtimeNs);
  assert.deepEqual(publish(2), ['skins'], '秒级修改时间和大小相同也发布新资源');
  assert.deepEqual(publish(3), [], '文件状态相同不重发');

  composing = true;
  keyboard.pollSharedPreferences();
  assert.equal(preview(), 'skin-old', '组字中延后应用新外观');
  composing = false;
  fs.renameSync(sharedPath, `${sharedPath}.later`);
  missingSharedSkin = true;
  keyboard.pollSharedPreferences();
  missingSharedSkin = false;
  assert.equal(preview(), 'skin-old', '已发布的目录临时不可读时保留现有皮肤');
  assert.equal(redraws, 0);
  fs.renameSync(`${sharedPath}.later`, sharedPath);
  keyboard.pollSharedPreferences();
  keyboard.pollSharedPreferences();
  assert.equal(shown, 'skin-new');
  assert.equal(redraws, 1, '恢复后在同一个编辑框刷新一次');

  const replacement = `${publisherFile}.replacement`;
  writeSkin(replacement, 'skin-alt', revisedTime);
  fs.renameSync(replacement, publisherFile);
  const replacementStat = systemFs.lstatSync(publisherFile);
  assert.notEqual(replacementStat.ino, newStat.ino);
  assert.equal(replacementStat.mtimeNs, newStat.mtimeNs);
  assert.deepEqual(publish(4), ['skins'], '改名替换保留时间戳时由文件身份识别');
  keyboard.pollSharedPreferences();
  assert.equal(shown, 'skin-alt');

  removeDirectory(publisher.localPath(skins));
  assert.deepEqual(publish(5), ['skins']);
  keyboard.pollSharedPreferences();
  assert.equal(shown, null, '设置端明确删除时清除本机镜像和旧外观');
  assert.equal(redraws, 3);

  assert.equal(dictionaryDrains, 0);
  userWordsMark = 'words-new';
  keyboard.syncSharedState();
  assert.equal(dictionaryDrains, 1, '设置端发布新词条后仍安排空闲重建');
  assert.equal(keyboard.userWordsDue, true);
  assert.equal(keyboard.personalDictionarySettled, false);
}

const directory = fs.mkdtempSync(path.join(repo, 'target/harmony-tests/skin-mirror-'));
try {
  checkLifecycle(directory);
  console.log('皮肤镜像识别同秒写入和同名替换，同一编辑框安全刷新及删除');
} finally {
  removeDirectory(directory);
}
