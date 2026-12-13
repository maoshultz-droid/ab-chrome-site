# AB Chrome для Apple Silicon

Требуются macOS 13 или новее, установленный Google Chrome и интернет для первой загрузки списков. Это бета-версия с локальной подписью ad hoc, без Apple Developer ID и нотаризации. Gatekeeper может заблокировать запуск.

## Установка или обновление

1. Выйди из предыдущей версии AB Chrome через меню со щитом. Это закроет управляемый Chrome. Сохрани работу перед выходом.
2. Открой DMG. Перетащи AB Chrome.app на ярлык Applications. При обновлении замени приложение. Извлеки образ. Для ZIP распакуй архив и перенеси приложение в «Программы».
3. Открой AB Chrome из «Программ». Нажми на щит в строке меню и выбери «Запустить Chrome». Приложение использует отдельный профиль. При обновлении настройки и профиль сохраняются.

Начиная с v0.9.6, приложение автоматически скачивает новые бета-версии с GitHub и устанавливает их при выходе через меню со щитом. Не запускай приложение с образа диска. Для замены AB Chrome.app нужна доступная для записи папка. Автообновление приложения можно отключить на вкладке «Основные» независимо от обновления списков.

## Удаление

В настройках отключи «Открывать меню при входе». Выйди из AB Chrome и перемести AB Chrome.app из «Программ» в Корзину. Установка не меняет основной профиль Google Chrome.

Пользовательские данные сохраняются. При необходимости после выхода удали через Finder только следующие папки. Сначала сохрани нужные закладки и данные отдельного профиля. Удаление первой папки уничтожит профиль AB Chrome, локальные сеансы и настройки.

- ~/Library/Application Support/AB Chrome
- ~/Library/Caches/AB Chrome
- ~/Library/Logs/AB Chrome

# English

Requires Apple Silicon, macOS 13 or later, Google Chrome and internet access on first launch. This beta is ad hoc signed, without Developer ID or notarization. Gatekeeper may block it.

Quit any previous version first. Open the disk image, drag AB Chrome.app to Applications and eject the image. Launch the installed app and select Start Chrome from the shield menu. To uninstall, turn off Open menu at login, quit AB Chrome and move the app to Trash. The three directories above retain the separate profile, cache and logs. Back up any needed data before removing them.

Starting with v0.9.6, AB Chrome automatically downloads newer v0.x releases from GitHub and installs them when you quit from the shield menu. Keep AB Chrome.app in a writable folder outside the disk image. You can disable app updates in General independently of filter list updates.
