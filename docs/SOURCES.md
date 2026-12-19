# Как проверить зависимости и сеть

Данные о сети проверены 15 декабря 2026 года. Источники загрузки Octez 26.1 и механизм обновления Tezos Baker проверены 19 декабря 2026 года. Команды для независимой проверки выполняют в отдельном рабочем каталоге. Владелец бейкера проходит настройку через приложение.

## Shadownet

[Teztnets](https://teztnets.com/shadownet-about) публикует [конфигурацию загрузки](https://teztnets.com/shadownet), [перечень сетей](https://teztnets.com/teztnets.json) и [сервис тестовых монет](https://faucet.shadownet.teztnets.com/). Для Shadownet и Mainnet в Tezos Baker 0.2.6 выбран Octez 26.1. Shadownet предназначена для длительной стабильной работы. Операторы рекомендуют проводить эксперименты с бейкерами в Bakingnet или профильных сетях. В 0.1.8 Shadownet выбирается по умолчанию. Сбои и конфликты подписи следует моделировать локально.

| Поле | Проверенное значение |
| --- | --- |
| L1 chain ID | `NetXsqzbfFenSTS` |
| Имя цепи | `TEZOS_SHADOWNET_2025-08-07T20:00:00Z` |
| Блок genesis | `BMJTFWBgqGUzsvW4JLS1XuCYnpH18pBsLb5UvPCv2eiNC5vUeps` |
| Активный протокол на дату проверки | `PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy` (Ushuaia2) |

Проверено через Teztnets и TzKT. Название `main` в пути RPC означает основную цепь конкретного узла. Выбранную сеть определяет ответ `chain_id`. При несовпадении идентификатора или недоступности локального RPC запуск подписи следует блокировать.

```bash
curl -fsS https://teztnets.com/shadownet | jq '{chain_name, genesis, default_bootstrap_peers, dal_config}'
curl -fsS https://rpc.shadownet.teztnets.com/chains/main/chain_id
curl -fsS https://api.shadownet.tzkt.io/v1/head | jq '{chain,chainId,protocol,level,timestamp}'
curl -fsS https://tezos-shadownet.octez.io/chains/main/blocks/head/context/constants |
  jq '{minimal_stake,minimal_frozen_stake,consensus_rights_delay,blocks_per_cycle,minimal_block_delay}'
```

[Справочник узлов Tezos](https://docs.tezos.com/architecture/nodes) содержит дополнительные источники. Значения из трёх RPC совпали на дату проверки. Величины `minimal_stake` и `minimal_frozen_stake` равнялись 6 000 000 000 и 600 000 000 микротезов. Использовать [правила распределения прав](https://octez.tezos.com/docs/active/baking_power.html) и константы локальной сети для текущего протокола. При задержке в два цикла сеть оценивает условия в конце цикла n для распределения прав на цикл n + 3. Наличие прав и подтверждённое участие проверяются отдельно.

## Mainnet в версии 0.1.8

Параметры обоих профилей закреплены в `internal/chain/chain.go`. Приложение выбирает одну сеть до инициализации служб. При смене сети процесс перезапускается. Сверяйте идентификатор и исходный блок через [узлы из справочника Tezos](https://docs.tezos.com/architecture/nodes). Приведённые ниже значения описывают параметры сборки. Текущую доступность RPC и совместимость протокола проверяйте повторно.

| Поле | Ожидаемое значение |
| --- | --- |
| L1 chain ID | `NetXdQprcVkpaWU` |
| Имя цепи | `TEZOS_MAINNET` |
| Блок genesis | `BLockGenesisGenesisGenesisGenesisGenesisf79b5d1CoW2` |
| Публичный RPC для высоты, проверки снимка и подключения Temple | [TzKT](https://rpc.tzkt.io/mainnet) |
| Резервный RPC для высоты и проверки снимка | [Tezos Foundation](https://rpc.tzbeta.net) |
| Снимок | [Tzinit, rolling](https://snapshots.tzinit.org/mainnet/rolling.html) |
| Поддерживаемый протокол для работы с делегатом | `PtUSHuaiA2pg9vB3Lruk6qkuvu55J41qxECxUuNRXj3HDFmykQy` (026) |

Ниже приведены только запросы на чтение. Они не требуют аккаунта.

```bash
for rpc in https://rpc.tzkt.io/mainnet https://rpc.tzbeta.net
do
  curl -fsS "$rpc/chains/main/chain_id"
  curl -fsS "$rpc/chains/main/blocks/genesis/hash"
  curl -fsS "$rpc/chains/main/blocks/head/protocols" | jq '{protocol,next_protocol}'
  curl -fsS "$rpc/chains/main/blocks/head/context/constants" |
    jq '{minimal_stake,minimal_frozen_stake,consensus_key_activation_delay,blocks_per_cycle,minimal_block_delay}'
done
```

Контроллер читает данные делегата по хешу проверенного блока на локальном узле. При смене протокола, несовпадении сети или повреждённых данных операции блокируются. Время активации рассчитывается по ожидаемому циклу, позиции блока в цикле и минимальному интервалу между блоками. Вывод об активации делается только после сверки действующего ключа.

Управляемый подписант Mainnet использует `launch local signer --socket` из Octez 26. Клиенту передаётся локатор вида `unix:///путь/к/сокету?pkh=tz1…`. Проверка открытого ключа следует [формату сообщений Octez 26.1](https://gitlab.com/tezos/tezos/-/blob/octez-v26.1/src/lib_signer_services/signer_messages.ml) и [обработчику запросов](https://gitlab.com/tezos/tezos/-/blob/octez-v26.1/src/bin_signer/socket_daemon.ml). Подробности и пределы проверки описаны в [SIGNER.md](SIGNER.md).

## Обновления Tezos Baker

[Инструкция для пользователя](GUIDE.ru.md#обновления-tezos-baker-и-octez) · [Реализация](../internal/updates) · [Управление установкой](../internal/control/updates.go)

- По [списку выпусков проекта](https://api.github.com/repos/ccubetez/tezos-baker/releases?per_page=100) контроллер выбирает самый большой допустимый номер `vX.Y.Z` среди последних 100 выпусков. Учитываются только версии новее установленной. Черновики пропускаются. Для предварительных сборок требуется согласие пользователя. [Описание GitHub Releases API](https://docs.github.com/en/rest/releases/releases#list-releases).
- Для выбранной платформы проверяются имя файла, адрес, состояние загрузки, размер и поле [`digest` в GitHub API](https://docs.github.com/en/rest/releases/assets#get-a-release-asset). Загрузчик сверяет SHA-256 файла `SHA256SUMS.txt` с его собственным `digest`. SHA-256 выбранного пакета должен совпадать и с `digest` пакета, и с единственной соответствующей строкой в этом файле. Перед установкой контроллер повторно проверяет выпуск и локальный пакет.
- Обе контрольные суммы поступают из одного репозитория GitHub. Проверка целостности не гарантирует подлинность издателя при компрометации репозитория. Сборка для Mac пока не подписана Apple Developer ID и не прошла нотариализацию.

## Установка Octez 26.1

- [Список релизов и SHA-256](https://octez.tezos.com/releases/), [примечания к версии 26.1](https://octez.tezos.com/docs/releases/version-26.html), [инструкция по установке](https://octez.tezos.com/docs/introduction/howtoget.html).
- [GitLab, тег octez-v26.1](https://gitlab.com/api/v4/projects/3836952/releases/octez-v26.1), коммит `9381a82cb2bb67aa58309cedec9c042c6a734ec7`.
- [Статические сборки Linux, пакет 81268428](https://gitlab.com/api/v4/projects/3836952/packages/81268428/package_files?per_page=100). Поля `file_name`, `size`, `file_sha256` относятся к конкретному выпуску. Размеры и контрольные суммы для четырёх платформ закреплены в [pins.go](../internal/install/pins.go). [Проверка подписанта](../internal/install/signer.go) сохраняет совместимость с ранее установленной проверенной версией 26.0 до перехода на 26.1.

| Файл Linux | Размер в байтах | SHA-256 |
| --- | ---: | --- |
| x86_64-octez-node | 109975480 | `9cab62463ae94e86cd4afdb79181b5ff15cfb25036cbc6f0aac0dbc7b86ce23a` |
| arm64-octez-node | 123780132 | `48e7e506d1f8df21c3e5303060a3242ecdff9843a9d5a4a7ec4c61c017fa4c32` |

### Ручная проверка Linux

Поместите загруженные `octez-node` и `octez-node.sig` в отдельную рабочую папку. [Публичный ключ](https://packages.nomadic-labs.com/octez.asc) содержит несколько подписывающих подключей. Сравните отпечаток основного ключа с опубликованным в [руководстве Octez](https://octez.tezos.com/docs/introduction/howtoget.html#getting-static-binaries). Команды проверяют закреплённый отпечаток, подписи двух разных подключей и контрольную сумму для x86-64. Для ARM64 подставьте хеш соответствующей строки таблицы.

```bash
(
  set -eu
  GNUPGHOME="$(mktemp -d)"
  export GNUPGHOME
  fingerprint=7AE089A61391B6C20186DE05AB2D2EF43BE148D3
  expected=9cab62463ae94e86cd4afdb79181b5ff15cfb25036cbc6f0aac0dbc7b86ce23a
  printf '%s  octez-node\n' "$expected" | sha256sum --check
  curl -fsS https://packages.nomadic-labs.com/octez.asc -o "$GNUPGHOME/octez.asc"
  gpg --batch --no-options --no-autostart --dearmor --output "$GNUPGHOME/octez.gpg" "$GNUPGHOME/octez.asc"
  gpg --batch --no-options --no-autostart --no-default-keyring --keyring "$GNUPGHOME/octez.gpg" \
    --status-fd 1 --verify octez-node.sig octez-node >"$GNUPGHOME/status"
  awk -v fp="$fingerprint" '
    $2=="VALIDSIG" {
      if ($NF!=fp) bad=1
      if (!seen[$3]++) count++
    }
    END {exit (bad || count!=2)}
  ' "$GNUPGHOME/status"
  echo 'Проверены хеш и ключ подписи Octez'
)
```

Адреса загрузок для x86-64 приведены ниже. На ARM64 заменить сегмент `x86_64` на `arm64`.

- [octez-node](https://octez.tezos.com/releases/octez-v26.1/binaries/x86_64/octez-node)
- [Отделённые подписи GPG](https://gitlab.com/api/v4/projects/3836952/packages/generic/octez-binaries-26.1/26.1/x86_64-octez-node.sig)

Для статических бинарников отдельно проверить [параметры Sapling](https://octez.tezos.com/docs/introduction/howtobuild.html). [Сценарий Zcash, на который ссылается Octez](https://raw.githubusercontent.com/zcash/zcash/713fc761dd9cf4c9087c37b078bdeab98697bad2/zcutil/fetch-params.sh), публикует следующие значения. Можно положить оба файла в `zcash-params` внутри отдельного каталога данных приложения и добавить родительский каталог в `XDG_DATA_DIRS` только для дочерних процессов Octez.

| Файл | Размер в байтах | SHA-256 |
| --- | ---: | --- |
| [sapling-spend.params](https://download.z.cash/downloads/sapling-spend.params) | 47958396 | `8e48ffd23abb3a5fd9c5589204f32d9c31285a04b78096ba40a79b75677efc13` |
| [sapling-output.params](https://download.z.cash/downloads/sapling-output.params) | 3592860 | `2f0ebbcbb9bb0bcffe95a397e7eba89c29eb4dde6191c339db88570e3f3fb0e4` |

### macOS

С версии 26 [документация Octez](https://octez.tezos.com/docs/introduction/tzinit-homebrew.html) рекомендует формулы сообщества Tzinit для macOS 14+ на Apple Silicon и Intel. Для Tezos Baker 0.2.6 проверены [архивы Tzinit octez-v26.1](https://github.com/drchrispinnock/homebrew-octez/releases/tag/octez-v26.1) и [формулы того же выпуска](https://github.com/drchrispinnock/homebrew-octez/tree/ea48f8a9f6874d4d467cb4aeff8f6d7228317cbc/Formula). Загрузчик сверяет размер и SHA-256 архивов. `octez-accuser` извлекается из архива `octez-baker`. Для `octez-signer-26.1/bin/octez-signer` отдельно проверяется распакованный файл.

| Архитектура | Размер подписанта в байтах | SHA-256 |
| --- | ---: | --- |
| Intel | 50435616 | `bee2482d21f74930e46a3f800c687780da0877c5745d98ff20bddd19cc82904a` |
| Apple Silicon | 50225328 | `2ddcb7e650e38167339544e71a8c566888dfb302ad7fca0607ed5f26207909e4` |

Homebrew устанавливает библиотеки. На Intel часть зависимостей может собираться локально. Если установлен Homebrew и подключён tap, текущую формулу можно проверить без запуска службы.

```bash
brew info --json=v2 drchrispinnock/octez/octez-node | jq '.formulae[] | {name,versions,dependencies}'
```

При ручной установке доверенного источника применяются `brew tap drchrispinnock/octez` и `brew install drchrispinnock/octez/octez-node`. Проверить фактическую версию через `octez-node --version`. Формула меняется со временем. Не запускать одновременно службу Homebrew и приложение на одних данных.

## Снимок и локальный узел

Пример ниже относится к Shadownet. [Сервис снимков Tzinit](https://snapshots.tzinit.org/shadownet/rolling.html) публикует обновляемые метаданные. Сверять уровень и хеш конкретного снимка с независимым источником, затем передавать ожидаемый хеш в [импорт Octez](https://octez.tezos.com/docs/user/snapshots.html). Оставлять встроенные проверки импорта включёнными.

```bash
(
  set -eu
  snapshot=https://snapshots.tzinit.org/shadownet/rolling
  curl -fsSI "$snapshot" | grep -i '^content-length:'
  header="$(curl -fsS "$snapshot.json" | jq -ce '.snapshot_header |
    select(.chain_name=="TEZOS_SHADOWNET_2025-08-07T20:00:00Z" and .mode=="rolling")')"
  level="$(printf '%s' "$header" | jq -er '.level | numbers')"
  hash="$(printf '%s' "$header" | jq -er '.block_hash | strings')"
  test -n "$hash"
  test "$hash" = "$(curl -fsS "https://rpc.shadownet.teztnets.com/chains/main/blocks/$level/hash" | jq -er '.')"
  test "$hash" = "$(curl -fsS "https://api.shadownet.tzkt.io/v1/blocks/$level" | jq -er '.hash')"
  printf 'Подтверждён блок %s %s\n' "$level" "$hash"
)
```

В ходе сверки 15 декабря 2026 года два сервиса подтвердили блок `6358039` с хешем `BLxRNvutV7Lurr7aojcEasQjvKP1AXdhNXyKRYc6aeFfBzwbJM8`. Заголовок HTTP указывал 1 024 683 008 байт. Это пример сверки метаданных. Текущий снимок будет другим, размер распакованной базы и временные файлы требуют дополнительного места.

Пример команд для **отдельной** проверки в пустой папке. Задать путь к данным, путь к уже загруженному снимку и проверенный хеш блока. Порт RPC должен быть свободен. При синхронизации с нуля пропустить обе команды `snapshot`.

```bash
octez-node config init --data-dir "${NODE_DIR:?}" --network https://teztnets.com/shadownet \
  --history-mode rolling --rpc-addr 127.0.0.1:18732
octez-node snapshot info "${SNAPSHOT:?}"
octez-node snapshot import "${SNAPSHOT:?}" --data-dir "${NODE_DIR:?}" --block "${BLOCK_HASH:?}"
octez-node run --data-dir "${NODE_DIR:?}"
```

После старта проверить локальный узел в отдельном окне. При сомнениях в происхождении процесса не привязывать к нему кошелёк.

```bash
curl -fsS http://127.0.0.1:18732/chains/main/chain_id
curl -fsS http://127.0.0.1:18732/chains/main/is_bootstrapped
curl -fsS http://127.0.0.1:18732/chains/main/blocks/head/header | jq '{level,timestamp}'
```

Для следующего этапа см. [руководство по запуску бейкера](https://docs.tezos.com/tutorials/join-dal-baker), [управление ключами](https://octez.tezos.com/docs/user/key-management.html), [проверку участия в DAL](https://octez.tezos.com/docs/shell/dal_run.html) и [проверку аттестаций](https://docs.tezos.com/tutorials/join-dal-baker/verify-rights). Во время проверки доступности публичных источников не выполнялись операции кошелька.


## Источники высоты Shadownet начиная с 0.1.2

Высоту сети контроллер получает у [Teztnets](https://rpc.shadownet.teztnets.com/chains/main/blocks/head/header) или [Octez](https://tezos-shadownet.octez.io/chains/main/blocks/head/header). Оба источника должны вернуть заголовок Shadownet с совпадающим идентификатором сети и свежей отметкой времени. Для отображения достаточно одного корректного ответа. Резервный запрос начинается при ошибке первого либо спустя секунду. Общий предел ожидания 6 секунд.

Перед импортом контроллер отдельно запрашивает идентификатор сети и хеш **точного уровня снимка**. При недоступности первого источника обе проверки повторяются на резервном. Если полученный идентификатор или хеш расходятся с ожидаемыми значениями, загрузка блокируется. Готовность к бейкингу по-прежнему определяется по локальному RPC и проверкам контроллера.


## История наград

С версии 0.2.2 после согласия для конкретного адреса и профиля приложение читает данные у TzKT через `api.tzkt.io` для Mainnet или `api.shadownet.tzkt.io` для Shadownet. До запроса `/v1/rewards/bakers/{address}` оно сверяет сеть и свежесть данных по `/v1/head`, затем границы циклов по `/v1/cycles`. Для сравнения двух 30-дневных периодов нужна история до 60 дней. Цикл учитывается, когда после его последнего блока известно ещё как минимум два блока.

В [схеме TzKT](https://api.tzkt.io/v1/swagger.json) для `BakerRewards` используются поля с окончаниями `Delegated`, `StakedOwn` и `StakedEdge` для блоков, аттестаций, DAL, раскрытия nonce и VDF. Это начисления до выплат делегаторам. Доля внешних стейкеров, комиссии за операции, штрафы и вознаграждения за обнаружение нарушений в сумму не входят. При ошибке источника нулевая сумма не подставляется.

В версии 0.2.8 раздел «Доходность» использует ту же выборку. Каждый цикл учитывается один раз по времени его окончания. Две разбивки общей суммы показывают одни и те же награды по источникам и по долям.

- Доходность своего стейка за цикл равна сумме полей `…RewardsStakedOwn`, делённой на `ownStakedBalance` за этот цикл и умноженной на 100%. За период складываются проценты по циклам без капитализации. Награды за делегирование и комиссия бейкера в числитель не входят. При разрыве в последовательности циклов, неизвестном или нулевом стейке вместо доходности за период будет прочерк.
- Доля успешных аттестаций рассчитывается по слотам. Сумма `attestations` делится на сумму `attestations` и `missedAttestations` по всем выбранным циклам.
- Упущенные награды равны сумме `missedBlockRewards`, `missedAttestationRewards` и `missedDalAttestationRewards`. TzKT не разбивает эти суммы по участникам. В них входит доля внешних стейкеров.

## Расчёт и проверка выплат

С версии 0.2.4 раздел «Выплаты» запрашивает отдельное согласие для сети и адреса. TzKT получает публичный адрес бейкера при расчёте и хеш операции при проверке. [Документация Tezos](https://docs.tezos.com/architecture/bakers) описывает автоматическое распределение наград за стейкинг. Порядок распределения наград за обычное делегирование выбирает бейкер. Ниже приведены правила этого приложения.

### Начисления за цикл

1. Контроллер сверяет сеть и актуальность индексатора по `/v1/head`, затем читает `/v1/cycles/{cycle}`. Цикл должен завершиться, после его последнего блока должны появиться ещё два блока.
2. Для одного цикла приложение сверяет сводку `/v1/rewards/bakers/{baker}` с каждой страницей [разбивки TzKT](https://api.tzkt.io/#operation/Rewards_GetRewardSplit) по адресу `/v1/rewards/split/{baker}/{cycle}`. Обе выборки поступают от TzKT. Такая сверка выявляет расхождения и неполные ответы. Перед подписанием проверьте ведомость самостоятельно.
3. В [схеме TzKT](https://api.tzkt.io/v1/swagger.json) используются `BakerRewards`, `RewardSplit` и `SplitDelegator`. Из снимка берётся `delegators[].delegatedBalance` в микротезах. Этот баланс исключает стейк. В списке могут остаться бывшие делегаторы с ещё заблокированными средствами после снятия стейка. Поэтому число строк может превышать `delegatorsCount`. Сумма делегированных балансов должна совпасть с `externalDelegatedBalance`. Неполные данные или повторные адреса блокируют расчёт.
4. Пустого ответа по наградам недостаточно для записи нуля. Для цикла без записи приложение дополнительно проверяет, что `/v1/delegates/{baker}` вернул указанного делегата, а запрос разбивки возвращает HTTP 204.

В распределение идут только пять полей наград за делегирование.

```text
pool = blockRewardsDelegated + attestationRewardsDelegated
     + dalAttestationRewardsDelegated + nonceRevelationRewardsDelegated
     + vdfRevelationRewardsDelegated
total = ownDelegatedBalance + externalDelegatedBalance
gross = floor(pool × delegatedBalance / total)
fee = floor(gross × feeBPS / 10000)
net = gross − fee
```

Две операции округления выполняются отдельно для каждого внешнего адреса с положительным делегированным балансом. Ставка `feeBPS` задаётся в базисных пунктах (5% = 500). За цикл выполняется равенство `pool = own + sum(fee) + sum(net)`. В `own` входят доля самого бейкера и остаток округления при распределении. Суммы в `net` включают ручные выплаты контрактам KT1. Награды за стейкинг, комиссии за операции и штрафы не включаются в `pool`. Сумма из графика наград охватывает больше категорий и не подходит для расчёта платежей.

### Переводы и подтверждение

Локальный журнал хранит начисления и ставку для рассчитанных циклов. Последующие изменения ставки действуют только для ещё не рассчитанных циклов. Перед запросом подписи приложение фиксирует пакет с адресами, суммами и уровнем узла. В запрос Temple `OPERATION_REQUEST` входят обычные переводы на адреса `tz1…`–`tz4…`, до 40 получателей. Контракты `KT1…` в запрос не попадают. Сетевые расходы, в том числе возможная плата за выделение места для пустого счёта, оплачиваются отдельно.

Для подтверждения используются `/v1/operations/{hash}` TzKT и [RPC локального узла Octez](https://octez.tezos.com/docs/ushuaia2/rpc.html). Блок должен быть новее уровня, записанного при подготовке пакета. Индексатор и узел должны видеть как минимум два следующих блока. Контроллер сверяет хеш блока по высоте и ищет хеш группы в `/chains/main/blocks/{hash}/operation_hashes/3`. Затем он читает группу через `operations/3/{offset}` с метаданными, сверяет сеть, отправителя, счётчики операций, получателей, суммы и результаты. Перед переводами допустима одна операция раскрытия публичного ключа (`reveal`).

Статус «Выплачено» требует выполнения всех ожидаемых переводов. Для автоматической фиксации ошибки всего пакета требуется хеш, полученный от Temple, и подтверждение отсутствия исполненных переводов. Хеш, введённый вручную, используется только для проверки успешной выплаты. Отсутствие хеша в индексе, недоступные метаданные старого блока или несовпадение сведений не доказывают, что платёж не состоялся. Автоматического повтора нет. [Порядок действий при неопределённом результате](GUIDE.ru.md#если-результат-выплаты-неизвестен).

## Параметры внешнего стейкинга

С версии 0.2.3 локальный узел сообщает параметры делегата через `/chains/main/blocks/<hash>/context/delegates/<pkh>`. Поле `active_staking_parameters` содержит текущие значения, а `pending_staking_parameters` — будущие значения с циклами активации. Максимальный множитель `global_limit_of_staking_over_baking` и задержка `delegate_parameters_activation_delay` доступны в `/chains/main/blocks/<hash>/context/constants`. См. [справочник RPC Octez 026](https://octez.tezos.com/docs/ushuaia2/rpc.html).

[Настройка стейкинга в протоколе 026](https://octez.tezos.com/docs/ushuaia2/staking.html) описывает вызов `set_delegate_parameters` на свой же адрес с суммой 0 XTZ. Temple получает оба параметра в одной операции. Множитель записывается в миллионных долях, комиссия — в миллиардных долях наград. Для лимита ×2 и комиссии 10% аргумент имеет вид `Pair 2000000 (Pair 100000000 Unit)`. Комиссия за операцию оплачивается отдельно. [Обычное делегирование](https://docs.tezos.com/architecture/bakers) имеет отдельный порядок выплат. Сохранённая для расчётов комиссия за делегирование не передаётся в этой операции.

## Temple в Chrome

Проверка протокола расширения выполнялась по исходникам Temple Wallet 2.0.35 и типам `@temple-wallet/dapp` 12.0.0. В сборке Chrome 2.0.35 библиотека Taquito 25.0.0 отклоняет `update_consensus_key` в обычном запросе пакета. Для смены ключа используется `SIGN_REQUEST` с распознаваемой операцией. Для стейкинга сохраняется `OPERATION_REQUEST`. Формат проверен кодировщиком `@taquito/local-forging` 25.0.0, контрольный пример подписи и хеша подготовлен с помощью Taquito 25.2.0. Код приложения не загружает скрипты с внешних сайтов.

- [Разрешённые страницы расширения](https://github.com/madfish-solutions/templewallet-extension/blob/2.0.35/webpack/manifest.ts) и [обмен сообщениями](https://github.com/madfish-solutions/templewallet-extension/blob/2.0.35/src/content-scripts/main.ts).
- [Сетевые параметры и запросы dApp в Temple](https://github.com/madfish-solutions/templewallet-extension/blob/2.0.35/src/lib/temple/back/dapp.ts) и [подтверждение в окне](https://github.com/madfish-solutions/templewallet-extension/blob/2.0.35/src/lib/temple/back/request-confirm.ts).
- [Назначение ключа и задержка активации](https://octez.tezos.com/docs/user/key-management.html) и [учёт собственного стейка](https://docs.tezos.com/tutorials/join-dal-baker/prepare-account).

- [Задержка активации ключа по циклам](https://octez.tezos.com/docs/active/proof_of_stake.html)

В 0.1.8 страница получает сеть и выбранный язык от локального контроллера. В Mainnet для назначения ключа и добавления в стейк требуется дополнительное подтверждение реальных средств. Поддержка этой сети экспериментальная. Сквозная отправка с реальными средствами при подготовке сборки не выполнялась.

Форматы сообщений зависят от версии расширения. При несовпадении разрешения, сети или формата ответа продолжение без проверки не предусмотрено.

## Watchdog и Telegram

С версии 0.2.5 [восстановление служб](GUIDE.ru.md#watchdog-и-telegram) настраивается отдельно от разрешения возобновить подписание в текущем сеансе. [Tezos предупреждает о риске запуска двух бейкеров](https://docs.tezos.com/tutorials/join-dal-baker/run-baker) для одного адреса. [Руководство Octez](https://octez.tezos.com/docs/user/key-management.html) описывает защиту от повторной подписи с помощью `--check-high-watermark`. У независимой копии профиля на другом компьютере может быть своя история.

- [BotFather](https://core.telegram.org/bots/features#botfather) создаёт бота и выдаёт токен. Если токен раскрыт, его можно заменить там же.
- [Схема экспорта Telegram Desktop](https://core.telegram.org/import-export) описывает `personal_information.user_id` в файле `result.json`. Для личного чата бот использует [числовой ID пользователя](https://core.telegram.org/api/bots/ids#user-ids) без преобразования. Для групп действует другая нумерация.
- Приложение отправляет сообщения через [sendMessage](https://core.telegram.org/bots/api#sendmessage) по HTTPS. При ограничении частоты Telegram может указать время ожидания в [retry_after](https://core.telegram.org/bots/api#responseparameters). Ответ Telegram подтверждает приём запроса, прочтение сообщения проверяет сам пользователь.
