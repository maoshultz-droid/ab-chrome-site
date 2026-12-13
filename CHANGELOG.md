# AB Chrome

## [v0.9.6 · Beta](https://github.com/maoshultz-droid/ab-chrome-site/releases/tag/v0.9.6)

- AB Chrome проверяет обновления на GitHub раз в сутки. Новая бета скачивается в фоне и устанавливается при выходе через меню приложения. Это можно отключить отдельно от обновления фильтров.
- С v0.9.5 и более ранних версий обновитесь вручную один раз. В Windows Portable сохраните папку Data. Ubuntu может запросить пароль администратора.
- Обработка запросов требует меньше выделений памяти. Эффект на время загрузки зависит от страницы.
- В бете нет нотаризации Apple и подписи Authenticode. Приложение доверяет выпускам этого репозитория и проверяет SHA-256. Контрольная сумма сама по себе не подтверждает издателя.

### English

- AB Chrome checks GitHub daily, downloads new betas in the background and installs them when you quit from the app menu. You can turn this off independently of filter updates.
- Upgrade manually once from v0.9.5 or earlier. Preserve Data for Windows Portable. Ubuntu may ask for administrator authentication.
- Request handling uses fewer memory allocations. Page load times vary by site.
- This beta lacks Apple notarization and Windows Authenticode. Updates trust releases from this repository and verify SHA-256. A checksum alone cannot authenticate the publisher.

## [v0.9.5 · Beta](https://github.com/maoshultz-droid/ab-chrome-site/releases/tag/v0.9.5)

Первая публичная бета для Apple Silicon, Windows x64 и Ubuntu amd64. Включает статистику задержки запросов, локальную фильтрацию и отдельный профиль Chrome.

First public beta for Apple Silicon, Windows x64 and Ubuntu amd64. Includes request latency statistics, local filtering and a separate Chrome profile.
