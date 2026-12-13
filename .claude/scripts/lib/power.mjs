// autopilot.mjs が使う、Windows の電源まわり。PC の設定は読むだけで、変えない。
// * keepAwake：回している間、Windows が勝手にスリープしないようにする（SetThreadExecutionState）
// * idleSeconds：人が最後にキーかマウスを触ってからの秒数（このプロセスのセッションの入力）
// * personUsing：人が使っているか。触ってからの秒数が読めて、決めた分より長いときだけ「使っていない」とする。
//   読めないとき（起動からの時間とほぼ同じ。人の画面と別のセッションから起動したときなど）は、「使っている」とみなしてスリープしない。
//   画面のロックは見ない（ほかのセッションのロック画面や Ctrl+Alt+Del の画面と見分けられないため）
// * wakeTimersAllowed：電源の設定「スリープ解除タイマーの許可」が「有効」か（「重要なスリープ解除タイマーのみ」では、タスク スケジューラで起こせない）
// * scheduleWake / unscheduleWake：起こす時刻に、タスク スケジューラの「タスクを実行するためにスリープを解除する」のタスクを置く・消す
// * sleepNow：スリープ（休止状態ではなく）にする
import { execFileSync, spawn } from "node:child_process";

const WAKE_TASK = "botler-autopilot-wake";
const ps = (script) =>
  execFileSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", script], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], windowsHide: true }).trim();

export function keepAwake() {
  // ES_CONTINUOUS | ES_SYSTEM_REQUIRED。この PowerShell が生きている間だけ効く。
  // Windows では親の node が落ちても子は残るので、親の pid が消えたら自分で終わる
  const script = `
$sig = '[DllImport("kernel32.dll")] public static extern uint SetThreadExecutionState(uint esFlags);'
$k = Add-Type -MemberDefinition $sig -Name Power -Namespace BotlerAutopilot -PassThru
while (Get-Process -Id ${process.pid} -ErrorAction SilentlyContinue) { [void]$k::SetThreadExecutionState([uint32]"0x80000001"); Start-Sleep -Seconds 30 }`;
  const child = spawn("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", script], { stdio: "ignore", windowsHide: true });
  return () => {
    try {
      child.kill();
    } catch {}
  };
}

export function idleSeconds() {
  const script = `
$sig = @'
[StructLayout(LayoutKind.Sequential)] public struct LASTINPUTINFO { public uint cbSize; public uint dwTime; }
[DllImport("user32.dll")] public static extern bool GetLastInputInfo(ref LASTINPUTINFO plii);
'@
# -PassThru は構造体の型も一緒に返す（配列になる）ので、型の名前で直接呼ぶ
Add-Type -MemberDefinition $sig -Name Idle -Namespace BotlerAutopilot
$i = New-Object BotlerAutopilot.Idle+LASTINPUTINFO
$i.cbSize = [System.Runtime.InteropServices.Marshal]::SizeOf($i)
if (-not [BotlerAutopilot.Idle]::GetLastInputInfo([ref]$i)) { throw "GetLastInputInfo が失敗した" }
# TickCount は約 24.9 日で負に回り、dwTime は 32 ビットで回るので、32 ビットの差で数える
$now = [long][Environment]::TickCount -band 0xFFFFFFFFL
$d = $now - [long]$i.dwTime
if ($d -lt 0) { $d += 0x100000000L }
[long]($d / 1000)`;
  return Number(ps(script));
}

export function personUsing(idleMinutes) {
  const idle = idleSeconds();
  const uptime = Number(ps("[long]((Get-Date) - (Get-CimInstance Win32_OperatingSystem).LastBootUpTime).TotalSeconds"));
  // 読めないときの値は「起動からの時間を 2^32 ミリ秒で割った余り」になる（dwTime が 32 ビットで回るため）。その余りと比べる
  const wrapped = uptime % 4294967.296;
  if (idle >= wrapped - 120 && idle <= wrapped + 120) return { using: true, why: "触ってからの時間が読めない" };
  return idle < idleMinutes * 60 ? { using: true, why: `${Math.floor(idle / 60)} 分前に触った` } : { using: false, why: `${Math.floor(idle / 60)} 分触っていない` };
}

// powercfg の出力は言語で変わるので、最後の二つの 16 進数（AC と DC の今の値）を読む
export function wakeTimersAllowed() {
  try {
    const out = execFileSync("powercfg", ["/query", "SCHEME_CURRENT", "SUB_SLEEP", "RTCWAKE"], { encoding: "utf8", windowsHide: true });
    const hex = [...out.matchAll(/0x([0-9a-f]{8})/gi)].map((m) => parseInt(m[1], 16));
    const ac = hex.at(-2);
    return { allowed: ac === 1, ac };
  } catch {
    return { allowed: false, ac: undefined };
  }
}

export function scheduleWake(time) {
  const at = new Date(time).toISOString();
  ps(`$a = New-ScheduledTaskAction -Execute 'cmd.exe' -Argument '/c exit'
$t = New-ScheduledTaskTrigger -Once -At ([datetime]'${at}')
$s = New-ScheduledTaskSettingsSet -WakeToRun -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName '${WAKE_TASK}' -Action $a -Trigger $t -Settings $s -Force | Out-Null`);
}

export function unscheduleWake() {
  try {
    ps(`Unregister-ScheduledTask -TaskName '${WAKE_TASK}' -Confirm:$false -ErrorAction Stop`);
  } catch {}
}

export function sleepNow() {
  // 第一引数 Suspend でスリープ（Hibernate なら休止状態）。force は false、起こすタイマーは止めない（false）
  ps(`Add-Type -AssemblyName System.Windows.Forms; [void][System.Windows.Forms.Application]::SetSuspendState('Suspend', $false, $false)`);
}
