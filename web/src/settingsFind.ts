// Search in Settings: which rows a query keeps. Every word of the query must
// be in what the row says (its title, hint and section) or in the other
// words people use for it, in any of the app's languages.

// words are those other names, by row.
export const words = {
  account: "sign out log out logout password 退出登录 登出 密码 密碼 выйти выход пароль войти",
  backup: "restore export import webdav icloud 恢复 恢復 还原 還原 导出 匯出 导入 匯入 同步 восстановить восстановление экспорт импорт резервная копия бэкап",
  guide: "onboarding tutorial welcome help 引导 引導 教程 教學 新手 帮助 說明 обучение руководство помощь начало знакомство",
  update: "version upgrade release changelog 版本 升级 升級 更新 версия обновление обновить выпуск",
  lang: "language english chinese 语言 語言 中文 英文 繁体 繁體 简体 簡體 russian язык русский английский",
  theme: "dark light night mode appearance 深色 浅色 淺色 夜间 夜間 暗黑 外观 外觀 主题 主題 тёмная светлая ночной режим оформление внешний вид тема",
  accent: "color colour theme 颜色 顏色 配色 强调色 強調色 цвет",
  login: "start at login startup boot autostart launch auto start 开机 開機 自启 自啟 自动启动 自動啟動 启动 啟動 автозапуск автозагрузка вход в систему запуск",
  silent: "hidden minimized background startup boot 静默 靜默 后台 背景 最小化 开机 開機 скрытый свёрнутый фоновый фон запуск",
  light: "memory ram webview 内存 記憶體 省内存 轻量 輕量 память озу",
  dock: "dock icon 程序坞 图标 圖示 значок иконка",
  menuSpeed: "menu bar tray status bar network speed 菜单栏 選單列 托盘 系統匣 网速 網速 строка меню трей скорость сети",
  links: "url scheme clash linker:// deep link 链接 連結 一键导入 一鍵匯入 ссылка ссылки схема",
  tun: "tun vpn virtual network card adapter enhanced mode helper global all apps games 增强 增強 虚拟网卡 虛擬網卡 网卡 網卡 全局 接管 游戏 遊戲 впн виртуальный адаптер сетевая карта глобальный все приложения игры расширенный",
  tailscale: "tailscale zerotier vpn mesh bypass 组网 組網 绕过 繞過 впн сеть обход",
  lan: "lan share gateway phone tv devices 局域网 區域網路 共享 网关 閘道 手机 手機 电视 電視 热点 локальная сеть раздача шлюз телефон телевизор устройства",
  networks: "wifi wi-fi ssid network home office router 无线 無線 路由器 公司 家里 家裡 自动切换 自動切換 сеть вайфай роутер дом работа",
  notes: "notify alert push message 提醒 推送 通知 消息 уведомления оповещения сообщения",
  ports: "port mixed listen socks http 端口 连接埠 連接埠 監聽 监听 7890 порт порты",
  test: "latency ping speed url delay 延迟 延遲 测速 測速 测试 測試 задержка пинг скорость тест проверка",
  hotkeys: "hotkey shortcut keyboard keys 快捷键 快速鍵 热键 熱鍵 键盘 鍵盤 горячие клавиши сочетание клавиатура",
  dns: "dns resolver doh nameserver resolve domain leak 域名 網域 解析 泄漏 洩漏 домен домены разрешение утечка резолвер",
  hosts: "hosts host override 解析 自定义 自訂 переопределение свои",
  fakeip: "fakeip fake-ip fake ip filter dns nas 真实 真實 ip настоящий реальный ip",
  ipv6: "v6 ip6 ipv6",
  stack: "tun stack gvisor system mixed 协议栈 協定棧 堆叠 стек",
  mtu: "tun mtu packet size 分片 包大小 размер пакета",
  strict: "tun strict route leak 严格路由 嚴格路由 泄漏 洩漏 строгая маршрутизация утечка",
  listeners: "listener inbound port users extra 入站 端口 連接埠 входящий порт порты пользователи",
};

const low = (s: string) => s.toLowerCase().normalize("NFKC").replace(/ё/g, "е");

// Latin and Cyrillic words match from their start ("tun", not
// "opportunity"); Chinese anywhere.
function has(text: string, word: string): boolean {
  if (!/^[a-zа-я0-9]/.test(word)) return text.includes(word);
  for (let i = text.indexOf(word); i >= 0; i = text.indexOf(word, i + 1)) if (i === 0 || !/[a-zа-я0-9]/.test(text[i - 1])) return true;
  return false;
}

export function finds(query: string, ...texts: (string | undefined)[]): boolean {
  const text = low(texts.filter(Boolean).join(" \n "));
  return low(query)
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => has(text, w));
}
