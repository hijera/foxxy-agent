# Установка FoxxyCode

FoxxyCode Agent основан на [coddy-agent](https://github.com/coddy-project/coddy-agent). Скрипты установки upstream `coddy.dev` устанавливают исходный проект, а не этот форк - используйте один из способов ниже.

## Архив релиза

Скачайте архив для своей платформы из **[GitHub Releases](https://github.com/hijera/foxxy-agent/releases)** (например, `foxxycode_X.Y.Z_linux_amd64.tar.gz`), распакуйте его и поместите бинарник **`foxxycode`** в `PATH` (Unix: `~/.local/bin`; Windows: `%LOCALAPPDATA%\Programs\foxxycode`).

Архивы Linux и macOS также содержат **`foxxycode.1`**, **`foxxycode.bash`** и **`foxxycode.zsh`** рядом с бинарником. Если бинарник находится в **`~/.local/bin`**, поместите их соответственно в **`~/.local/share/man/man1/foxxycode.1`**, **`~/.local/share/bash-completion/completions/foxxycode`** и **`~/.local/share/zsh/site-functions/_foxxycode`**; **`foxxycode update`** будет обновлять их вместе с бинарником, поэтому **`man foxxycode`** и Tab-completion не отстанут от работающего релиза (см. [update.md](update.md#man-страница-и-автодополнения-рядом-с-бинарником)).

Создайте конфигурацию, если её нет.

```bash
if [ ! -f "$HOME/.foxxycode/config.yaml" ]; then
  tmp="$(mktemp)" &&
    curl -fsSL https://raw.githubusercontent.com/hijera/foxxy-agent/0.3.66/config.example.yaml -o "$tmp" &&
    mkdir -p ~/.foxxycode &&
    mv "$tmp" ~/.foxxycode/config.yaml
  status=$?
  rm -f "$tmp"
  (exit "$status")
fi
```

Замените **`0.3.66`** в этом URL на установленный релиз, чтобы пример соответствовал схеме бинарника.

Ручная установка не устанавливает systemd unit. В Linux, чтобы **`foxxycode serve`** работал как сервис вашей учётной записи, после настройки ключа провайдера один раз выполните **`foxxycode serve install`**: он запишет **`~/.config/systemd/user/foxxycode.service`** для установленного вами бинарника, включит его и запустит в **`~/FoxxyCode`**. См. [руководство по сервису](../operate/serve.md#как-пользовательский-сервис-systemd-в-linux).


## Пакеты для Linux (deb, rpm)

Каждый релиз рядом с архивами публикует **`.deb`** и **`.rpm`** для **x86_64** и **arm64**, так
что FoxxyCode можно поставить так же, как остальную систему, и так же удалить. На машине, которую вы
администрируете, выбирайте этот путь вместо ручной установки из архива. Файлы учитывает база пакетов,
man-страница и автодополнения оболочки подключаются за вас, а `foxxycode update` знает, что спорить с
вашим пакетным менеджером не нужно.

**Debian, Ubuntu и производные дистрибутивы**

```bash
version=0.3.66
arch=amd64
curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/foxxycode_${version}_linux_${arch}.deb" &&
  curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/SHA256SUMS" &&
  grep -F "foxxycode_${version}_linux_${arch}.deb" SHA256SUMS | sha256sum -c - &&
  sudo apt-get install "./foxxycode_${version}_linux_${arch}.deb"
```

**Fedora, RHEL, openSUSE и производные дистрибутивы**

```bash
version=0.3.66
arch=amd64
curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/foxxycode_${version}_linux_${arch}.rpm" &&
  curl -fsSLO "https://github.com/hijera/foxxy-agent/releases/download/${version}/SHA256SUMS" &&
  grep -F "foxxycode_${version}_linux_${arch}.rpm" SHA256SUMS | sha256sum -c - &&
  sudo dnf install "./foxxycode_${version}_linux_${arch}.rpm"
```

Замените **`0.3.66`** на нужный релиз, а на 64-битном ARM замените **`amd64`** на **`arm64`**. Примеры скачивают **`SHA256SUMS`** и проверяют выбранный пакет перед запуском установщика. В openSUSE вместо команды **`dnf`** выполните **`sudo zypper install ./foxxycode_${version}_linux_${arch}.rpm`**.

Пакеты предлагают **`tmux`**, но не устанавливают его. FoxxyCode работает и без него, а консоль FoxxyCode
хорошо работает внутри tmux, потому что сессия там переживает закрытый терминал или оборванное
SSH-соединение. **`apt`** показывает его в списке *Suggested packages*; поставьте его командой
**`sudo apt-get install tmux`** или **`sudo dnf install tmux`**.

### Что устанавливает пакет

| Путь | Что |
|------|------|
| **`/usr/bin/foxxycode`** | Полный бинарник (**`http`**, **`ui`**, **`scheduler`**, **`memory`**, **`cli`**, **`browser`**, **`gateway`**, **`swarm`**) |
| **`/usr/share/man/man1/foxxycode.1.gz`** | **`man foxxycode`** |
| **`/usr/share/bash-completion/completions/foxxycode`** | автодополнение bash |
| **`/usr/share/zsh/site-functions/_foxxycode`** | автодополнение zsh |
| **`/usr/lib/systemd/user/foxxycode.service`** | пользовательский юнит systemd для **`foxxycode serve`**, установлен и **не включён** |
| **`/usr/share/doc/foxxycode/config.example.yaml`** | отправная точка для **`~/.foxxycode/config.yaml`** |
| **`/usr/share/doc/foxxycode/LICENSE`**, **`copyright`** | лицензия |

Пакет ни для кого не включает юнит, и в нём нет ни системного сервиса, ни системной учётной записи,
ни файлов в **`/etc`**. Конфигурация, сессии, скилы и учётные данные остаются в **`~/.foxxycode`**
пользователя, который запускает FoxxyCode, поэтому один установленный пакет обслуживает всех
пользователей машины, у каждого своё состояние, и что запускать - консоль, HTTP-шлюз, редактор через
ACP, сервис - каждый пользователь решает сам. Сообщение при установке говорит, что юнит на месте и не
включён; **`foxxycode serve install`**, запущенный от имени пользователя, для которого предназначен
сервис, включает и запускает его (см.
[руководство по сервису](../operate/serve.md#как-пользовательский-сервис-systemd-в-linux)).

### Первый запуск

```bash
mkdir -p ~/.foxxycode
cp /usr/share/doc/foxxycode/config.example.yaml ~/.foxxycode/config.yaml
# set a provider key in ~/.foxxycode/config.yaml
foxxycode
```

### Обновление и удаление

Обновляйтесь через пакетный менеджер или дайте FoxxyCode скачать пакет релиза за вас от root - оба пути
приводят к одному результату, а **`foxxycode update`** от обычного пользователя сообщит об этом вместо
того, чтобы молча заменить файл из пакета (см. [update.md](update.md#установки-которыми-владеет-пакетный-менеджер)).

```bash
sudo apt-get install ./foxxycode_<newer>_linux_amd64.deb   # or dnf install ./...rpm
sudo foxxycode update -y                                   # downloads and installs the package
foxxycode serve install                                    # if you run the service: restart it on the new binary
```

Работающий сервис держит бинарник, с которым запустился, до перезапуска, а перезапуск и выполняет
последняя строка; обновление печатает такое же напоминание.

```bash
foxxycode serve uninstall        # first, as each user that enabled the service
sudo apt-get remove foxxycode    # or: sudo dnf remove foxxycode
rm -rf ~/.foxxycode ~/FoxxyCode      # only if you also want the sessions, config and workspace gone
```

Удаление пакета не может добраться до **`~/.config`** каждой учётной записи, поэтому включённый
сервис остаётся включённым, а удаление печатает команды, которые его убирают
([Удаление сервиса](../operate/serve.md#удаление-сервиса)).

Репозитория apt или dnf, на который можно подписаться, нет. Пакеты - это файлы релиза, поэтому
новая версия появляется, когда вы ставите более новый файл или запускаете **`sudo foxxycode update`**, а
фоновый **`apt upgrade`** её не принесёт.

### Самостоятельная сборка пакетов

```bash
make deb
make rpm
```

См. [build.md](../contributing/build.md#пакеты-распространения).

## macOS (Homebrew)

Если издатель настроил tap, замените **`owner/name`** его именем. Для установки без tap скачайте архив macOS из [релизов](https://github.com/hijera/foxxy-agent/releases).

```bash
brew install owner/name/foxxycode
```

Каждый релиз рядом с архивами публикует **`foxxycode.rb`**, собранный с контрольными суммами
macOS-архивов того же тега. Cask ставит тот же бинарник **`foxxycode`**, что лежит в архиве для macOS,
а также **`man foxxycode`** и автодополнения bash и zsh. **`tmux`** он не ставит. Его caveats, которые
выводятся после установки и командой **`brew info --cask foxxycode`**, рекомендуют **`brew install tmux`**
для консольной сессии, которая переживает терминал. Удаление идёт через Homebrew.

```bash
brew uninstall --cask foxxycode      # brew zap --cask foxxycode also removes ~/.foxxycode
```

Для обновления из tap выполните **`brew upgrade --cask foxxycode`**.

Для **`brew install --cask foxxycode`** по имени FoxxyCode должен попасть в один из собственных
репозиториев Homebrew, и этот вопрос ещё открыт. Открытые консольные программы Homebrew направляет в
**homebrew/core** как формулу, которая собирается из исходников, поэтому cask выше служит нашим
собственным каналом распространения и в Homebrew не подаётся. Весь путь, включая то, что
сейчас его блокирует, описан в [homebrew.md](homebrew.md).

**`foxxycode update`** распознаёт установку через Homebrew и отсылает к **`brew upgrade`** вместо того,
чтобы заменять файл, который отслеживает Homebrew, - **`brew upgrade --cask foxxycode`** для этого cask
и **`brew upgrade foxxycode`** для формулы. Homebrew отказывается работать под **`sudo`**, так что
привилегированного обходного пути здесь нет.

Если macOS блокирует первый запуск, потому что бинарник не нотаризован, снимите флаг карантина
командой **`xattr -d com.apple.quarantine "$(which foxxycode)"`**.

## Android (Termux)



Скачайте архив для **Android** с [GitHub Releases](https://github.com/hijera/foxxy-agent/releases), распакуйте его и добавьте `foxxycode` в `PATH`. Полные команды приведены на странице [Android (Termux)](android.md#установка).

В Termux скачивается сборка для Android - **`foxxycode_X.Y.Z_android_arm64.tar.gz`** на
64-битном ARM-устройстве и **`foxxycode_X.Y.Z_android_amd64.tar.gz`** на x86_64. Архив для Linux там
не запускается. Termux, нацеленный на Android 10 и новее, запускает каждую программу через
компоновщик Android, а тот отвергает статический исполняемый файл с ошибкой
**`has unexpected e_type: 2`**. В остальном установка такая же, как в Linux - **`~/.local/bin`**,
man-страница и автодополнения в **`~/.local/share`** и блок в **`~/.bashrc`**. То, что на
устройстве отличается (программы, которые запускает FoxxyCode, сертификаты, работа **`foxxycode serve`** в
фоне), описано на отдельной странице [Android (Termux)](android.md).

## После установки

```bash
export PATH="$HOME/.local/bin:$PATH"
foxxycode -v
# edit ~/.foxxycode/config.yaml
foxxycode serve            # every subsystem config.yaml enables, in this terminal
foxxycode serve --daemon   # in the background, restarted if it dies
foxxycode serve install    # Linux: as a systemd user service
```

В Linux с systemd **`foxxycode serve install`** вместо этого запускает FoxxyCode как пользовательский сервис
вашей учётной записи. Команда включает юнит, который установил пакет, или записывает свой для
вручную установленного бинарника и запускает сервис с рабочей папкой **`~/FoxxyCode`**.
**`foxxycode serve uninstall`** снова убирает его. Про лог, работу после выхода из системы и удаление
читайте в [руководстве по сервису](../operate/serve.md#как-пользовательский-сервис-systemd-в-linux). Там, где
systemd нет, используйте **`foxxycode serve --daemon`**.

## Windows

### MSI для текущего пользователя

Скачайте `foxxycode-desktop_<version>_windows_amd64.msi` со страницы [GitHub Releases](https://github.com/hijera/foxxy-agent/releases). Там же доступны отдельные ZIP-архивы CLI и настольного приложения. Сверьте SHA-256 установщика с записью в `SHA256SUMS` того же релиза.

Откройте MSI двойным щелчком или выполните команду в PowerShell из папки с файлом. Подставьте номер версии вместо `<version>`.

```powershell
msiexec /i .\foxxycode-desktop_<version>_windows_amd64.msi
```

Чтобы собрать MSI из исходников в Windows, выполните `make msi` в Git Bash или MSYS2. Установщик появится в папке `dist`.

Установщик помещает два бинарника в **`%LOCALAPPDATA%\Programs\foxxycode`**. В **`foxxycode.exe`** входит полная
версия CLI с **`-p`**, интерактивной консолью и **`acp`**. Файл **`foxxycode-desktop.exe`** запускает графический
интерфейс на WebView2. Установщик создаёт ярлык в меню "Пуск" и добавляет каталог в начало пользовательской
переменной **`Path`**. Права администратора не нужны. Откройте новый терминал и выполните **`foxxycode -p "..."`**
для разового запроса. Для запуска настольного приложения используйте ярлык.

Чтобы обновить оба бинарника, установите более новый MSI. Команда **`foxxycode update`** обновляет только CLI.
Принудительное восстановление командой **`msiexec /fa <path-to-the-msi>`** вернёт оба бинарника из пакета,
даже если вы обновили CLI отдельно.
Не запускайте **`foxxycode-desktop update`**, иначе команда заменит настольное приложение бинарником CLI.

Каталог установки фиксирован. Параметр **`INSTALLFOLDER`** в командной строке его не меняет.
Если каталог уже есть в **`Path`**, установщик сохраняет запись. Он распознаёт абсолютный путь и
**`%LOCALAPPDATA%\Programs\foxxycode`**, в том числе в кавычках или с обратной косой чертой в конце.

Для удаления воспользуйтесь параметрами Windows или командой **`msiexec /x <path-to-the-msi>`**.
Windows удалит оба бинарника, ярлык и запись, которую установщик добавил в **`Path`**.
Настройки и сессии останутся в **`%USERPROFILE%\.foxxycode`**.

Если проект ещё не сохранён и рабочий каталог не задан явно, при запуске из меню "Пуск" приложение откроет
папку **`FoxxyCode`** в "Документах" Windows. При удалении приложения файлы в этой папке сохранятся.

### Куда ставится FoxxyCode

| Что | Путь |
|------|------|
| CLI | `%LOCALAPPDATA%\Programs\foxxycode\foxxycode.exe` |
| Настольное приложение | `%LOCALAPPDATA%\Programs\foxxycode\foxxycode-desktop.exe` |
| Конфигурация | `%USERPROFILE%\.foxxycode\config.yaml` |
| Сессии и память | `%USERPROFILE%\.foxxycode\sessions\` |

Каталог пользователя берётся из **`$env:USERPROFILE`** (`%USERPROFILE%`), `$HOME` для этого **не** подходит, потому что в Windows PowerShell и Git Bash на `$HOME` нельзя полагаться (в Git Bash `$HOME` может отличаться от `%USERPROFILE%`).

### PATH в текущей сессии

После добавления каталога бинарника в **пользовательский** `PATH` новые терминалы подхватывают его автоматически, а терминал, из которого вы устанавливали, **нет**. Откройте новый терминал или обновите переменную на месте.

```powershell
$env:Path = [Environment]::GetEnvironmentVariable("Path","User") + ";" + [Environment]::GetEnvironmentVariable("Path","Machine")
```

(Если у вас есть Chocolatey, подойдёт и `refreshenv`.)

### Интеграции с редакторами и агентами - указывайте абсолютный путь

Некоторые харнесы запускают **`foxxycode acp`** через `cmd /c` или `sh -c` и не наследуют пользовательский `PATH`. Чтобы не ловить ошибки подключения вида "command not found", указывайте в клиентах абсолютный путь.

```text
%LOCALAPPDATA%\Programs\foxxycode\foxxycode.exe
```

## Docker

```bash
docker compose pull && docker compose up -d
```

См. [Docker](docker.md).

## Обновление

```bash
foxxycode update -y
```

См. [update.md](update.md).

## Сборка из исходников

См. [build.md](../contributing/build.md) и раздел README **Other installation methods**.

<!-- docsgen:source sha256=24ce97e1237298ba -->
