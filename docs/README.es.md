# Tezos Baker

[English](README.en.md) · **Español** · [Français](README.fr.md) · [日本語](README.ja.md) · [Русский](README.ru.md)

**[Descargar Tezos Baker 0.3.2](https://github.com/ccubetez/tezos-baker/releases/tag/v0.3.2)**

[macOS (.zip)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/Tezos-Baker-0.3.2-macOS.zip) · [Linux x86-64 (.deb)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/tezos-baker_0.3.2_amd64.deb) · [Linux ARM64 (.deb)](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/tezos-baker_0.3.2_arm64.deb) · [Sumas de comprobación SHA-256](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/SHA256SUMS.txt)

**Tezos Baker te guía paso a paso para poner en marcha tu propio validador de Tezos en macOS o Linux, aunque no sepas programar.** En Tezos, un validador se llama *baker*. Comprueba los bloques y, cuando la red lo selecciona, confirma su validez o propone un bloque nuevo.

La aplicación ejecuta Octez en tu equipo. El asistente revisa lo que ya tienes configurado, te indica el siguiente paso y te avisa cuando hay que esperar una confirmación de la red.

Esta guía cubre **Tezos Baker 1.0.0**. Los enlaces de arriba indican qué versión vas a descargar. Si usas una anterior, consulta la versión mínima indicada para cada función.

![Pantalla de inicio con las opciones de configurar un baker local o supervisar uno en marcha](screenshots/welcome-es.png)

> **Empieza en Shadownet**, la red de pruebas predeterminada. **La compatibilidad con Mainnet y Ledger es experimental.** En Mainnet se usan XTZ reales. Aún no hemos probado el proceso completo con fondos reales ni verificado la firma con un Ledger físico.

## Instala la aplicación

Descarga el paquete para tu equipo desde los enlaces de arriba y comprueba su suma SHA-256 antes de abrirlo. La opción **Code → Download ZIP** de GitHub contiene el [código fuente](#cómo-compilar-la-aplicación).

| Sistema | Paquete | Instalación |
| --- | --- | --- |
| macOS 14 o posterior, con Apple Silicon o Intel | `Tezos-Baker-0.3.2-macOS.zip` o [.tar.gz](https://github.com/ccubetez/tezos-baker/releases/download/v0.3.2/Tezos-Baker-0.3.2-macOS.tar.gz) | Descomprime el archivo y mueve Tezos Baker a Aplicaciones. Esta versión carece de firma Developer ID y de certificación notarial de Apple. |
| Debian o Ubuntu, x86-64 | `tezos-baker_0.3.2_amd64.deb` | Ábrelo con el instalador de paquetes del sistema. |
| Debian o Ubuntu, ARM64 | `tezos-baker_0.3.2_arm64.deb` | Ábrelo con el instalador de paquetes del sistema. |

Para una actualización manual, pulsa **Detener y salir** en la versión anterior y conserva la carpeta de datos. Desde la versión 0.2.6 también puedes usar [Actualizaciones](#actualizaciones).

**Al abrir la aplicación por primera vez**, elige el idioma antes de seleccionar el modo de configuración. Puedes cambiarlo después en la barra superior.

## Elige el modo de configuración

- **Configurar un baker local** abre el asistente. Puedes probar los dos primeros pasos sin tener un monedero.
- **Ya tengo un baker en marcha** te permite supervisar una dirección pública mientras tu baker sigue funcionando. Este modo no importa claves, no firma operaciones ni transfiere el historial de firmas.

## Firmante físico Ledger

**Desde la versión 0.3.3** · Función experimental sin probar en un Ledger físico. Empieza en Shadownet. Sigue estas instrucciones para la clave y el firmante de los pasos 5 y 6. Solo las claves del equipo permiten guardar la contraseña e iniciar la firma automáticamente al iniciar sesión.

Esta versión reconoce Nano X, Nano S Plus, Stax y Flex con Tezos Baking 2.x y una compilación de Octez con soporte USB. En el Ledger, la red principal sigue siendo Mainnet incluso al usar Shadownet, que tiene un historial de firmas independiente. **Solo puede haber una ruta de baking autorizada a la vez.** Al cambiar a Mainnet, la aplicación nunca sustituye la autorización de Shadownet, ni viceversa.

Antes de conectar o verificar el Ledger, detén el baker y el firmante y termina las operaciones pendientes en Temple. La aplicación cierra automáticamente la sesión inactiva del monedero. Si antes usabas una clave local, conserva la copia de seguridad, desactiva la firma automática y elimina la contraseña del firmante guardada en Ajustes.

1. Conecta **un solo Ledger por USB**. Introduce el PIN únicamente en el dispositivo y abre **Tezos Baking**. En el paso 5 o en **Baker**, pulsa **Conectar Ledger**. La clave privada permanece en el dispositivo. Nunca escribas la frase de recuperación en Tezos Baker.
2. Comprueba la dirección `tz1` completa en el Ledger, la red y la ruta en la aplicación. Usa una clave Ed25519 exclusiva en `m/44'/1729'/2'/0'` para Shadownet o `m/44'/1729'/1'/0'` para Mainnet. Detén cualquier otro firmante del delegado. Marca la casilla y elige **Autorizar baking en Ledger** o **Usar Ledger** si ya lo autorizaste. Confirma en el dispositivo solo si los datos coinciden. Nunca restablezcas los límites de protección contra la doble firma.
3. Conserva la dirección del delegado. Usa Temple para asignar la clave pública si hace falta, gestionar la cuenta y votar cambios del protocolo. Espera a que el nodo muestre esa misma clave como activa. Pulsa **Verificar Ledger** y, cuando todo esté listo, **Iniciar baker**.
4. Mantén Tezos Baking abierto. Si se desconecta el USB, la firma se detiene. Vuelve a conectar el mismo Ledger, repite la verificación y reinicia manualmente. Nunca uses dos firmantes a la vez para el mismo delegado.

## Configuración automática

**Disponible a partir de la versión 0.2.0.** Si usas una versión anterior, sigue los siete pasos que se indican más abajo.

1. Selecciona **Shadownet** y **Configurar un baker local**. Comprueba el tamaño de las descargas y pulsa **Configurar y sincronizar**. La aplicación instalará los componentes de Octez que falten e iniciará la sincronización. Solo ofrece una instantánea para una base de datos nueva y conserva los datos existentes. En macOS, la instalación de bibliotecas de Homebrew requiere una autorización aparte.
2. Sigue los **pasos 3 a 5**. Confirma las operaciones en Temple, crea una clave local independiente y espera a que la red la active. Comprueba que la aplicación ha confirmado la sincronización y que tu staking es suficiente.
3. Elige tu voto sobre Liquidity Baking y confirma que ningún otro baker puede firmar por este delegado. Mainnet requiere una confirmación adicional. Pulsa **Iniciar baker** una vez. La aplicación inicia el nodo DAL y el firmante local si aún no están en marcha, repite las comprobaciones e inicia el baker. Si el sistema te lo pide, introduce la contraseña de la clave local.

Si falla la verificación de la instantánea, elige **Sincronizar sin instantánea**. Puede tardar más.

Con el perfil ya configurado, **Iniciar baker** también arranca y sincroniza el nodo si está detenido. La autorización caduca a los 8 minutos o si el inicio se cancela o se interrumpe. Si se agota el tiempo, el nodo sigue sincronizándose. Vuelve a pulsar el botón cuando esté listo.

## Desbloqueo del firmante local

**A partir de la versión 0.2.1**, entra en **Ajustes → Desbloqueo del firmante** en el perfil actual. Usa la contraseña que elegiste al crear la clave de consenso local. Nunca introduzcas aquí la contraseña de Temple.

- **Introducir contraseña** es la opción predeterminada. Se te pedirá cada vez que inicies el firmante.
- **Touch ID** en un Mac compatible te pedirá la huella antes de que la aplicación lea la contraseña del llavero. La clave de consenso permanece en el archivo cifrado de Octez.
- **Automático** recupera la contraseña del llavero de macOS o de Secret Service en Linux. Úsalo solo en un equipo de confianza. Quien tenga acceso a tu sesión desbloqueada podría iniciar la firma.

Para guardar la contraseña, selecciona Touch ID o Automático, pulsa **Recordar tras verificar** e inicia el firmante. Introduce la contraseña en la ventana del sistema. La aplicación la guardará solo cuando el firmante confirme la clave pública correcta. Conserva una copia aparte.

**Olvidar contraseña** desactiva el inicio automático del baker y conserva la clave y el historial de firmas. Si falla el borrado, desbloquea el llavero y pulsa **Volver a eliminar**. Para cerrar una sesión activa, detén el baker y el firmante.

### Iniciar el baker al iniciar sesión

1. Activa **Abrir al iniciar sesión** y pon en marcha el baker con el desbloqueo automático. Espera a que esté en funcionamiento.
2. En Ajustes, revisa la red, el delegado, la clave de consenso y el voto sobre Liquidity Baking. Confirma que ningún otro baker puede firmar por este delegado. Mainnet exige una confirmación adicional.
3. Pulsa **Activar el inicio automático del baker**. La aplicación hace un solo intento al iniciar sesión y dispone de 8 minutos para las comprobaciones. Si detienes el baker, cancelas el inicio o sales de la aplicación, el arranque automático del baker se desactiva. Tras un fallo o una suspensión, comprueba el estado antes de volver a intentarlo.

## Pon en marcha tu primer baker de prueba

1. **Equipo.** Conecta el equipo a la corriente y comprueba el espacio libre. Elige la carpeta de datos e instala Octez y los servicios del baker. En macOS, el instalador puede pedirte que instales bibliotecas de Homebrew.
2. **Nodo de Tezos.** Para acelerar la primera sincronización, puedes usar una instantánea verificada. Si ya tienes una base de datos, inicia el nodo de la forma habitual. Espera a que la aplicación confirme la sincronización.
3. **Cuenta.** Usa una cuenta aparte para las pruebas en la extensión de Temple para Chrome. Comprueba que tanto Temple como Tezos Baker muestran Shadownet. Conecta Temple o introduce tu dirección pública. Si necesitas fondos, pulsa **Obtener XTZ de prueba**. Si la cuenta figura como **Sin registrar**, delega en tu propia dirección desde Temple y espera hasta que el delegado aparezca como **Activo**.
4. **Staking.** Compara los valores de **Staking propio** y **Poder de baking** con los mínimos que muestra el asistente. Si tienes que aumentar la cantidad de XTZ en staking, revisa y confirma la operación en Temple. Reserva algunos XTZ para las comisiones.
5. **Clave de consenso.** Crea una clave local independiente. Antes de autorizar la asignación en Temple, comprueba que la clave pública de la solicitud coincide con la que muestra la aplicación. Si la activación está pendiente, espera a que la red la confirme. La cuenta atrás es una estimación. Solo tienes que asignar la clave una vez.
6. **Servicios.** Pulsa **Iniciar DAL** para activar el nodo que comprueba la disponibilidad de los datos. Cuando tenga conexiones, pulsa **Desbloquear firmante**. Si el sistema te lo pide, introduce la contraseña de la clave de consenso local.
7. **Iniciar el baking.** Asegúrate de que ningún otro baker pueda firmar por el mismo delegado. Pulsa **Iniciar baker**, revisa tu voto sobre Liquidity Baking y confirma. La aplicación espera a que Baker y Accuser confirmen el inicio y vuelve a comprobar el nodo y el firmante.

**Nunca introduzcas en Tezos Baker la frase de recuperación ni la clave privada de tu monedero.** Conserva la dirección del delegado en tu monedero. No envíes XTZ a la dirección de la clave de consenso. Antes de aprobar una solicitud en Temple, comprueba la cuenta, la red y la operación.

## Comprueba que tu baker participa en la red

**Baker en marcha** indica que el proceso se ha iniciado. La red puede tardar en asignarte una tarea. En **Baker → Actividad de la dirección**, busca una atestación cuyo nivel de bloque sea superior al que tenía el nodo al iniciar el baker. Una atestación anterior no confirma la participación de esta sesión.

Si un servicio se detiene, abre **Registro**. Anota el nombre del servicio, el código de salida o la señal y la recomendación de la aplicación. Conserva intacto el historial de firmas. Evita compartir registros completos, contraseñas o archivos del monedero.

Mantén el equipo conectado a la corriente y a internet. **Evitar suspensión** ayuda a que el equipo siga funcionando durante los periodos de inactividad. Cerrar la tapa del portátil puede interrumpir el nodo. Para detener todos los servicios que gestiona la aplicación, pulsa **Detener y salir**.

## Panel y recompensas

**Desde la versión 0.2.2**, abre **Resumen**. La vista sencilla muestra la próxima tarea conocida, las atestaciones y la participación en DAL. La vista avanzada permite consultar los servicios, los últimos eventos y el voto de Liquidity Baking del baker en marcha. Los gráficos de CPU y memoria reflejan el uso de todo el equipo y se reinician al salir de la aplicación.

**El historial de recompensas está desactivado por defecto.** Si lo activas, la aplicación envía a TzKT la dirección pública del delegado para la red seleccionada. Puedes desactivarlo en Resumen o Ajustes. El baker funciona sin esta opción.

Elige 24 horas, 7 días o 30 días. Cada ciclo se contabiliza cuando termina. El gráfico muestra las recompensas brutas antes de los pagos a los delegadores. Excluye la parte de otros participantes en el staking, las comisiones de las operaciones y las penalizaciones. Si no terminó ningún ciclo en ese período, el total será cero.

## Eventos y notificaciones

**Desde la versión 0.3.2**, abre **Eventos** para la red y el baker seleccionados. Pulsa la campana para ver las notificaciones.

1. **Calendario** muestra las tareas de los próximos 16 bloques y cuándo terminan el ciclo y el período de votación. Las horas son aproximadas y se muestran en tu zona horaria. En una ronda de reserva, el baker puede crear el bloque si hace falta.
2. Las **Notificaciones** se guardan en este equipo. En **Ajustes** de Eventos, activa **Notificaciones del sistema**, elige los tipos de eventos y pulsa **Enviar prueba**. Mantén la aplicación en ejecución. Recibirás un aviso cuando queden 10 GiB de espacio libre o menos.
3. **Resumen diario** muestra los datos de hoy o ayer. El tiempo activo del baker solo cubre el período observado. Un guion indica que faltan datos. Las recompensas se asignan al día en que termina el ciclo. Los datos sobre recompensas y delegadores requieren permisos independientes para consultar TzKT.
4. Configura un **Recordatorio de pagos** una vez, a diario o cada 7, 14 o 30 días. Revisa los importes en **Pagos**. El recordatorio nunca transfiere fondos.

Cuando se programe la activación del protocolo, comprueba si tu versión de Octez es compatible. Si hay dudas, abre **Actualizaciones**. La disponibilidad de una versión nueva de Octez por sí sola no confirma la compatibilidad.

## Ingresos e historial de recompensas

**Desde la versión 0.2.8**, abre **Ingresos** y elige 7, 30 o 60 días. Esta vista usa el mismo permiso de TzKT que el Resumen. Selecciona un ciclo terminado para ver el desglose de las recompensas brutas y la participación en los turnos de atestación asignados.

Para cada ciclo, la aplicación divide las recompensas del stake propio entre el importe de ese stake en el mismo ciclo. Suma los porcentajes sin capitalizarlos ni anualizarlos. Las recompensas perdidas por bloques, atestaciones y DAL incluyen la parte de los stakers externos y se muestran por separado.

Pulsa **Exportar CSV** para guardar el período elegido. El archivo incluye la red, la dirección pública del baker, las horas de cierre en UTC y los importes en mutez (1 XTZ = 1 000 000 de mutez).

## Delegadores y stakers

**Desde la versión 0.3.0**, abre **Delegadores**. Pulsa **Cargar participantes** para permitir que la aplicación envíe a TzKT la dirección pública de tu baker para esta red. Este permiso es independiente de los permisos para ingresos y pagos. Con la aplicación abierta y el nodo sincronizado, la lista se actualiza cada 15 minutos.

Elige 7, 30 o 60 días. El historial comienza con la primera consulta guardada en este equipo. Una dirección puede figurar como delegador y como staker, pero solo cuenta una vez en el total. Selecciona una dirección para ver sus saldos y los pagos registrados en este equipo. El importe pendiente puede incluir fondos ya reservados para un pago.

**CSV** exporta todos los participantes actuales y anteriores del historial local, aunque hayas filtrado la tabla. Para revisar una transferencia, abre **Pagos**. Consultar la lista y exportar el archivo no requiere firma.

## Votaciones sobre el protocolo

**Desde la versión 0.3.1**, abre **Gobernanza** tras sincronizar el nodo. Consulta la fase, el tiempo estimado, los resultados y tu poder de voto al inicio del período sin conectar una cartera. La votación de Liquidity Baking se configura por separado.

1. Apoya una propuesta ya publicada durante la fase de propuestas. En exploración y promoción puedes votar a favor, en contra o abstenerte. Durante la pausa y la adopción no hay votación.
2. Para firmar necesitas un delegado `tz1` activo con derecho a voto en el protocolo 026. Compara el hash completo con el anuncio de los desarrolladores. Verifica la red, el delegado, el período y tu elección en la aplicación y en Temple para Chrome. Mainnet requiere una confirmación adicional. Cancela si solo ves bytes o si algún dato difiere.
3. Vuelve a **Gobernanza** y actualiza los datos. Si el resultado es incierto, consulta el hash de la operación en la red elegida. No se reenvía automáticamente. Borrar el registro local no anula un voto registrado en la cadena.

## Staking externo y comisiones

**Desde la versión 0.2.3**, abre **Baker → Staking externo** cuando el nodo esté sincronizado. Este paso es opcional en el asistente. Los nuevos bakers pueden dejar desactivado el staking externo. Desactivarlo después no impide la delegación ni devuelve los fondos que otras personas ya hayan puesto en staking.

1. Revisa los parámetros vigentes y los cambios pendientes. Para aceptar staking externo, selecciona **Modificar → Público**. Elige el límite como múltiplo de tu propio stake y el porcentaje de las **recompensas** de los demás stakers que conservarás. Comprueba la capacidad disponible estimada.
2. Pulsa **Revisar en Temple**. En Chrome, verifica la red, la cuenta del delegado y ambos valores. Debe aparecer una sola operación `set_delegate_parameters` de **0 XTZ a tu propia cuenta**, más la comisión de red. Mainnet requiere una confirmación adicional. Nunca introduzcas tu frase de recuperación en la aplicación.
3. Tras aprobar la operación, comprueba el ciclo de activación que indica el nodo local. Hasta entonces se mantienen los valores anteriores.

La **comisión por delegación** se guarda en tu equipo. Cambiarla no genera una operación en la red. El panel muestra las recompensas antes de los pagos.

## Pagos a delegadores

**Desde la versión 0.2.4**, la aplicación calcula automáticamente los pagos de los ciclos finalizados. **Tú confirmas cada lote en Temple.** La red distribuye por separado las recompensas de staking. Prueba primero en Shadownet.

1. Con el nodo sincronizado y el delegado activo, abre **Pagos**. Guarda aquí o en **Baker** la comisión por delegación (del 0 al 100 %, con hasta dos decimales). Si no cobras comisión, indica un 0 %. La tarifa vigente se aplica a todos los cálculos nuevos, incluso los de ciclos anteriores. Los importes registrados no cambian.
2. **Revisa los pagos anteriores.** Haz una copia de seguridad del perfil antes de migrar. El registro local no detecta pagos efectuados desde otra aplicación u otro equipo. Elige el primer ciclo sin pagar. Se propone el último ciclo finalizado y puedes elegir entre los últimos 60.
3. Define el **Pago mínimo** (1 XTZ por defecto). Los importes inferiores se acumulan por destinatario. Autoriza por separado el envío de la dirección pública del baker y los hashes de los pagos a TzKT para esta red y pulsa **Activar el cálculo**.
4. Comprueba las **Recompensas** del ciclo y el saldo **Pendiente**. La aplicación reparte las recompensas por delegación en proporción a los saldos delegados en la instantánea del ciclo, incluida la parte del saldo líquido del baker. Deduce tu comisión de cada parte externa. Gestiona y registra los pagos a contratos KT1 manualmente fuera de la aplicación.
5. Pulsa **Revisar pagos**. Comprueba la red, el origen, cada destinatario e importe y el total del lote de hasta 40 destinatarios. Confirma que no has efectuado ya esos pagos. Pulsa **Abrir Temple** y comprueba los datos en Chrome antes de firmar con la cartera del delegado. No hace falta la clave de consenso. Reserva fondos para las comisiones de red y posibles costes de asignación de cuentas. Mainnet requiere una confirmación adicional.
6. En **Historial de pagos**, espera al estado **Pagado**. **Enviado** indica que Temple devolvió un hash. La aplicación contrasta la operación con TzKT y el nodo local. Para exportar la tabla completa, pulsa **CSV** y elige una carpeta. Los importes se expresan en mutez (1 XTZ = 1 000 000 mutez).

**Si tienes dudas sobre el resultado, no vuelvas a enviar el pago.** Mantén el cálculo activado para la verificación. Revisa las solicitudes abiertas, el historial de Temple y las operaciones de la red elegida. Si falta el hash, introduce solo el de este lote. Si ya hay un hash, la verificación es obligatoria incluso si el pago falló.

Solo se puede desbloquear manualmente un lote sin hash. Espera al menos 10 minutos desde la solicitud. Cierra las solicitudes abiertas y comprueba en Temple y en la cadena que el pago no se realizó. Solo entonces marca la casilla, escribe `NOT_PAID` y pulsa **Desbloquear lote**. El bloqueo no caduca. Un desbloqueo incorrecto puede duplicar el pago.

## Watchdog y Telegram

**Desde la versión 0.2.5**, abre **Watchdog** en la red elegida. La supervisión está desactivada de forma predeterminada.

1. Activa **Supervisión** para detectar fallos de los servicios, atestaciones perdidas, poco espacio en disco y pagos pendientes de revisión.
2. Con **Recuperación automática**, la aplicación puede reiniciar el nodo DAL si falla o el nodo Tezos si deja de avanzar mientras la red sigue produciendo bloques. Para reanudar la firma hace falta un permiso adicional.
3. Inicia el baker con el desbloqueo automático del firmante local. Comprueba que ningún otro baker pueda firmar por este delegado, incluso tras un reinicio. Pulsa **Permitir en esta sesión**. Mainnet exige una confirmación adicional. Detener el baker manualmente o salir de la aplicación revoca el permiso. Si la recuperación se bloquea, revisa el registro y conserva el historial de firmas.

### Recibir avisos en un chat privado de Telegram

1. Envía `/newbot` a [@BotFather](https://t.me/BotFather). Abre tu nuevo bot y pulsa **Iniciar**.
2. El ID del chat privado es tu ID numérico de usuario. En [Telegram Desktop](https://desktop.telegram.org/), ve a **Ajustes → Avanzados → Exportar datos de Telegram**. Elige solo los datos de tu cuenta y el formato JSON. Abre `result.json` en tu equipo y copia el número `user_id` de `personal_information`. No compartas el archivo.
3. En **Watchdog → Conectar Telegram**, introduce el token del bot y el ID del chat. Autoriza el almacenamiento y los avisos para esta red. Pulsa **Probar y guardar** y comprueba que el mensaje llegó al chat correcto. Evita que el token aparezca en direcciones web, capturas de pantalla o mensajes a otros bots.

Deja **Supervisión** activada para recibir avisos automáticos. El token y el ID se guardan en el llavero de macOS o en Secret Service de Linux. Telegram recibe el nombre de la red y el texto del aviso. Desde el chat no se puede controlar el baker ni autorizar pagos. Los avisos requieren que la aplicación esté abierta y que el equipo esté activo y conectado.

## Actualizaciones

**Desde la versión 0.2.6**, abre **Actualizaciones** en el menú lateral. Cada red tiene sus propios ajustes. Ambas comparten la misma aplicación.

1. Pulsa **Comprobar ahora** o activa **Comprobar a diario** para consultar GitHub Releases al iniciar la aplicación y cada 24 horas mientras esté abierta. Para recibir solo versiones estables, deja desactivada la opción de incluir versiones de prueba. Puedes activar las descargas en segundo plano por separado.
2. Si hace falta, pulsa **Descargar**. Cuando el paquete pase la verificación, espera a que se confirmen las operaciones pendientes en Temple y detén el baker y el nodo. Pulsa **Instalar…**, revisa la versión y confirma. En Linux, autoriza la instalación en el diálogo del sistema. Sal y vuelve a abrir la aplicación desde Finder o el menú de aplicaciones. Si necesitas instalar el paquete manualmente, pulsa **Ver paquete** antes de salir.
3. Pulsa **Actualizar Octez** o activa **Actualizar Octez automáticamente**. Solo se actualiza la copia gestionada por el perfil activo cuando los servicios están detenidos. Las versiones 0.2.6 a 1.0.0 de Tezos Baker permiten actualizar a Octez 26.1. Cada versión de la aplicación especifica la versión de Octez compatible. Las instalaciones externas se conservan.

La aplicación coteja la suma SHA-256 del paquete con los metadatos de GitHub y con `SHA256SUMS.txt`. Ambos proceden del mismo repositorio y no acreditan de forma independiente la identidad del editor. La versión para macOS carece de firma de Apple Developer ID. Tras actualizar, comprueba las versiones instaladas e inicia el nodo cuando quieras.

## Diagnóstico

**Desde la versión 0.2.7**, abre **Diagnóstico** en el menú lateral. La aplicación realiza las comprobaciones al iniciarse, cada 30 segundos y después de actualizar Octez, incluso con Watchdog desactivado.

1. Pulsa **Comprobar ahora** para actualizar los resultados. Si se perdió una atestación, un fallo del servicio observado al mismo tiempo puede dar una pista. La causa podría ser otra.
2. Si aparece **Reparar automáticamente**, pulsa el botón, revisa la acción y confírmala. La aplicación puede volver a iniciar un nodo Tezos o DAL que se detuvo de forma inesperada o restablecer la protección contra la suspensión con los ajustes actuales. Respeta las paradas manuales. El diagnóstico nunca inicia el baker ni autoriza la firma. Para la recuperación sin intervención, configura [Watchdog](#watchdog-y-telegram) por separado.
3. Pulsa **Guardar informe** y elige una carpeta. El archivo JSON se guarda en tu equipo. No incluye direcciones de billeteras, claves, contraseñas, rutas de archivos ni registros completos. Revísalo antes de compartirlo.

## ¿Ya tienes un validador en otro equipo?

Empieza con el modo de supervisión. Esta versión no migra un baker en funcionamiento. Si dos bakers firman por el mismo delegado, puedes recibir una sanción. Consulta las [instrucciones de Octez](https://octez.tezos.com/docs/introduction/howtorun.html) antes de planificar el traslado.

## Cómo compilar la aplicación

El proyecto usa Go 1.27.5, Node.js 24 y Python 3. Para crear paquetes de Linux también necesitas `dpkg-deb`. La interfaz utiliza WebKitGTK en Linux y Cocoa con WKWebView en macOS.

Abre una terminal en la carpeta del proyecto. Después de instalar las dependencias, ejecuta `npm run build` antes de los comandos de Go. Así se crea la carpeta `ui/dist`, cuyo contenido Go incorpora a la aplicación.

```sh
npm ci
npm run check
npm test
npm run build
go mod verify
go test -buildvcs=false ./...
python3 scripts/package.py --target macos
# Para crear paquetes de Debian, cambia macos por linux en el último comando.
```

Encontrarás los paquetes en `release/`. También puedes consultar la [guía completa en ruso](GUIDE.ru.md), los [requisitos del sistema en ruso](PLATFORMS.md), las [pruebas y limitaciones en ruso](TESTS.md) y los [avisos de terceros](../THIRD_PARTY_NOTICES.txt).

[← Descripción general del proyecto](../README.md)
