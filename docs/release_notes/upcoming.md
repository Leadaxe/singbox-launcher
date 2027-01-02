# Upcoming release — черновик

Сюда складываем пункты, которые войдут в следующий релиз. Перед релизом переносим в `X-Y-Z.md` и очищаем этот файл.

## EN
### Highlights
- **Backup from L×Box.** A mixin that refers to a DNS server or a rule set of the Russian domains & IPs preset works after the backup is loaded: the preset has another name in the launcher, and the mixin used to point at a server that is not there.

### Technical / Internal
- Contract 1.1.310: names of a paired preset in `mixins[]`, in the value and in the condition of the target.
- Daemon protocol stubs are taken in full from core 1.15.0-lx.1-rc.19.

## RU
### Основное
- **Копия из L×Box.** Миксин, который ссылается на DNS-сервер или набор правил пресета «Russian domains & IPs», работает после загрузки копии. В лаунчере этот пресет называется иначе, и миксин указывал на сервер, которого нет.

### Техническое / Внутреннее
- Контракт 1.1.310: имена пресета-пары в `mixins[]`, в значении и в условии цели.
- Стабы протокола демона целиком взяты из ядра 1.15.0-lx.1-rc.19.
