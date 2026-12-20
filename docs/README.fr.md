# Tezos Baker

[English](README.en.md) · [Español](README.es.md) · **Français** · [日本語](README.ja.md) · [Русский](README.ru.md)

**[Télécharger Tezos Baker 1.0.0](https://github.com/ccubetez/tezos-baker/releases/tag/v1.0.0)**

[macOS (.zip)](https://github.com/ccubetez/tezos-baker/releases/download/v1.0.0/Tezos-Baker-1.0.0-macOS.zip) · [Linux x86-64 (.deb)](https://github.com/ccubetez/tezos-baker/releases/download/v1.0.0/tezos-baker_1.0.0_amd64.deb) · [Linux ARM64 (.deb)](https://github.com/ccubetez/tezos-baker/releases/download/v1.0.0/tezos-baker_1.0.0_arm64.deb) · [Sommes de contrôle SHA-256](https://github.com/ccubetez/tezos-baker/releases/download/v1.0.0/SHA256SUMS.txt)

**Tezos Baker vous aide à faire fonctionner votre propre validateur Tezos sur Mac ou Linux, même si vous n’avez jamais programmé.** Sur Tezos, un validateur s’appelle un *baker*. Il vérifie les blocs et, lorsque le réseau le sélectionne, atteste la validité d’un bloc ou en propose un nouveau.

L’application exécute Octez sur votre ordinateur. L’assistant vérifie ce qui est déjà configuré, vous guide à chaque étape et vous indique quand attendre une confirmation du réseau.

Ce guide décrit **Tezos Baker 1.0.0**. Les liens ci-dessus indiquent la version proposée au téléchargement. Si vous utilisez une version antérieure, vérifiez la version minimale requise pour chaque fonction.

![Choix entre la configuration d’un baker local et le suivi d’un baker déjà en service](screenshots/welcome-fr.png)

> **Commencez sur Shadownet**, le réseau de test par défaut. **La prise en charge de Mainnet et de Ledger reste expérimentale.** Les opérations sur Mainnet engagent de vrais XTZ. Nous n’avons pas testé le parcours complet avec des fonds réels ni vérifié la signature sur un Ledger physique.

## Installer l’application

Téléchargez le fichier adapté à votre ordinateur à l’aide des liens ci-dessus et vérifiez sa somme de contrôle SHA-256 avant de l’ouvrir. L’option **Code → Download ZIP** de GitHub fournit le [code source](#compilation).

| Système | Fichier | Installation |
| --- | --- | --- |
| macOS 14 ou version ultérieure, Apple Silicon ou Intel | `Tezos-Baker-1.0.0-macOS.zip` ou [.tar.gz](https://github.com/ccubetez/tezos-baker/releases/download/v1.0.0/Tezos-Baker-1.0.0-macOS.tar.gz) | Décompressez l’archive et déplacez Tezos Baker dans le dossier Applications. Cette version ne porte pas de signature Developer ID et n’a pas été notariée par Apple. |
| Debian ou Ubuntu, x86-64 | `tezos-baker_1.0.0_amd64.deb` | Ouvrez le fichier avec le gestionnaire de paquets de votre système. |
| Debian ou Ubuntu, ARM64 | `tezos-baker_1.0.0_arm64.deb` | Ouvrez le fichier avec le gestionnaire de paquets de votre système. |

Pour une mise à jour manuelle, sélectionnez d’abord **Arrêter et quitter** dans l’ancienne version. Conservez votre dossier de données. À partir de la version 0.2.6, vous pouvez aussi utiliser [Mises à jour](#mises-à-jour).

**Au premier lancement**, choisissez votre langue avant de sélectionner un mode de configuration. Vous pourrez ensuite la modifier dans la barre supérieure.

## Choisir un mode

- **Configurer un baker local** lance l’assistant. Vous pouvez effectuer les deux premières étapes sans portefeuille.
- **J’ai déjà un baker en service** permet de suivre l’activité d’une adresse publique. Laissez votre baker actuel en ligne. Le mode de suivi n’importe aucune clé, ne signe aucune opération et ne transfère pas l’historique des signatures.

## Signataire matériel Ledger

**À partir de la version 0.3.3** · Cette fonction expérimentale n’a pas été testée sur un Ledger physique. Commencez sur Shadownet. Suivez ces consignes pour la clé et le signataire aux étapes 5 et 6. Seules les clés sur cet ordinateur permettent d’enregistrer le mot de passe et de lancer la signature à l’ouverture de session.

Cette version reconnaît les modèles Nano X, Nano S Plus, Stax et Flex avec Tezos Baking 2.x et une version d’Octez compatible USB. Sur le Ledger, le réseau principal reste Mainnet même sur Shadownet, qui utilise un historique de signatures distinct. **Un seul chemin de baking peut être autorisé à la fois.** Le passage à Mainnet ne remplace jamais l’autorisation donnée pour Shadownet, et inversement.

Avant de connecter ou de vérifier le Ledger, arrêtez le baker et le signataire, puis terminez les opérations en cours dans Temple. L’application ferme automatiquement la session inactive du portefeuille. Si vous utilisiez une clé locale, conservez sa sauvegarde, désactivez la signature automatique et supprimez le mot de passe du signataire enregistré dans les réglages.

1. Branchez **un seul Ledger en USB**. Saisissez votre code PIN uniquement sur l’appareil et ouvrez **Tezos Baking**. À l’étape 5 ou dans **Baker**, cliquez sur **Connecter Ledger**. La clé privée reste sur l’appareil. Ne saisissez jamais votre phrase de récupération dans Tezos Baker.
2. Vérifiez l’adresse `tz1` complète sur le Ledger, puis le réseau et le chemin dans l’application. Utilisez une clé Ed25519 dédiée au chemin `m/44'/1729'/2'/0'` sur Shadownet ou `m/44'/1729'/1'/0'` sur Mainnet. Arrêtez tout autre signataire de ce délégué. Cochez la case et choisissez **Autoriser le baking sur Ledger** ou **Utiliser Ledger** si la clé est déjà autorisée. Confirmez sur l’appareil uniquement si tout correspond. Ne réinitialisez jamais les seuils de protection contre la double signature.
3. Conservez l’adresse du délégué. Utilisez Temple pour attribuer la clé publique si nécessaire, gérer le compte et voter sur les mises à jour du protocole. Attendez que le nœud indique que cette même clé est active. Cliquez sur **Vérifier Ledger**, puis sur **Démarrer le baker** une fois les autres contrôles terminés.
4. Gardez Tezos Baking ouvert. Une déconnexion USB interrompt la signature. Rebranchez le même Ledger, vérifiez-le et relancez le baker manuellement. N’utilisez jamais deux signataires simultanément pour un même délégué.

## Configuration automatique

**Disponible à partir de la version 0.2.0.** Si vous utilisez une version antérieure, suivez les sept étapes ci-dessous.

1. Sélectionnez **Shadownet** puis **Configurer un baker local**. Vérifiez la taille des téléchargements et cliquez sur **Configurer et synchroniser**. L’application installe les composants Octez manquants et lance la synchronisation. Elle propose un instantané uniquement pour une nouvelle base et conserve les données existantes. Sur macOS, l’installation des bibliothèques Homebrew nécessite une autorisation distincte.
2. Suivez les **étapes 3 à 5**. Confirmez les opérations dans Temple, créez une clé locale distincte et attendez son activation par le réseau. Vérifiez que l’application confirme la synchronisation et que votre mise est suffisante.
3. Choisissez votre vote sur le Liquidity Baking et confirmez qu’aucun autre baker ne peut signer pour ce délégué. Mainnet exige une confirmation supplémentaire. Cliquez une fois sur **Démarrer le baker**. L’application démarre le nœud DAL et le signataire local si nécessaire, vérifie à nouveau leur état et lance le baker. Si le système vous le demande, saisissez le mot de passe de la clé locale.

Si la vérification de l’instantané échoue, choisissez **Synchroniser sans instantané**. Cela peut prendre plus de temps.

Avec un profil déjà configuré, **Démarrer le baker** démarre et synchronise d’abord le nœud si celui-ci est arrêté. L’autorisation expire au bout de 8 minutes ou en cas d’annulation ou d’interruption. Si ce délai est dépassé, le nœud poursuit la synchronisation. Cliquez à nouveau quand il est prêt.

## Déverrouiller le signataire local

**À partir de la version 0.2.1**, ouvrez **Réglages → Déverrouillage du signataire** dans le profil actuel. Utilisez le mot de passe choisi à la création de la clé de consensus locale. Ne saisissez jamais le mot de passe de Temple ici.

- **Saisir le mot de passe** est le mode par défaut. La saisie est demandée à chaque démarrage du signataire.
- **Touch ID** sur un Mac compatible demande votre empreinte avant que l’application lise le mot de passe dans le trousseau. La clé de consensus reste dans le fichier chiffré d’Octez.
- **Automatique** récupère le mot de passe dans le trousseau macOS ou via Secret Service sous Linux. Réservez ce mode à un ordinateur de confiance. Une personne ayant accès à votre session déverrouillée pourrait lancer la signature.

Pour enregistrer le mot de passe, choisissez Touch ID ou Automatique, cliquez sur **Mémoriser après vérification** et démarrez le signataire. Saisissez le mot de passe dans la fenêtre du système. L’application l’enregistre uniquement après confirmation de la bonne clé publique par le signataire. Gardez une copie séparée.

**Oublier le mot de passe** désactive le démarrage du baker à la connexion et conserve la clé ainsi que l’historique des signatures. Si la suppression échoue, déverrouillez le trousseau et cliquez sur **Réessayer la suppression**. Pour fermer une session active, arrêtez le baker et le signataire.

### Démarrer le baker à la connexion

1. Activez **Ouvrir à la connexion**, puis démarrez le baker avec le déverrouillage automatique. Attendez la confirmation du démarrage.
2. Dans Réglages, vérifiez le réseau, le délégué, la clé de consensus et le vote sur le Liquidity Baking. Confirmez qu’aucun autre baker ne peut signer pour ce délégué. Mainnet exige une confirmation supplémentaire.
3. Cliquez sur **Activer le baking à la connexion**. L’application effectue une seule tentative à la connexion et dispose de 8 minutes pour les vérifications. Si vous arrêtez le baker, annulez le démarrage ou quittez l’application, le démarrage automatique du baker est désactivé. Après un échec ou une mise en veille, vérifiez l’état avant de relancer le baker.

## Lancer votre premier baker sur Shadownet

1. **Ordinateur.** Branchez votre ordinateur sur secteur et vérifiez l’espace libre. Choisissez un dossier de données, puis installez Octez et les services du baker. Sur macOS, l’installation peut nécessiter des bibliothèques Homebrew.
2. **Nœud Tezos.** Pour accélérer la première synchronisation, choisissez **Utiliser un instantané** et vérifiez sa provenance. Si vous avez déjà une base de données, démarrez le nœud normalement. Attendez la confirmation de la synchronisation.
3. **Compte.** Dans l’extension Temple pour Chrome, utilisez un compte distinct réservé aux tests. Vérifiez que Temple et Tezos Baker affichent tous les deux Shadownet. Connectez Temple ou saisissez votre adresse publique. Si besoin, cliquez sur **Obtenir des XTZ de test**. Si votre compte n’est pas encore inscrit comme délégué, déléguez à votre propre adresse dans Temple et attendez que le statut du délégué passe à **Actif**.
4. **Staking.** Comparez votre mise personnelle et votre puissance de baking aux seuils affichés. Si nécessaire, cliquez sur **Staker avec Temple**, vérifiez le montant et confirmez l’opération dans Temple. Gardez des XTZ disponibles pour les frais.
5. **Clé de consensus.** Créez une clé distincte sur votre ordinateur. Avant de confirmer son attribution, vérifiez que la clé publique affichée dans Temple correspond exactement à celle de l’application. Si l’activation est en attente, laissez le réseau la traiter. Le compte à rebours donne une estimation. Inutile de soumettre une seconde demande.
6. **Services.** Cliquez sur **Démarrer le DAL**. Ce nœud vérifie la disponibilité des données. Une fois les connexions établies, cliquez sur **Déverrouiller le signataire**. Si le système vous le demande, saisissez le mot de passe de la clé de consensus locale.
7. **Démarrer le baking.** Assurez-vous qu’aucun autre baker ne peut signer pour le même délégué. Cliquez sur **Démarrer le baker**, vérifiez votre vote sur le Liquidity Baking et confirmez. L’application attend que les services Baker et Accuser signalent leur démarrage, puis vérifie à nouveau le nœud et le signataire.

**Ne saisissez jamais la phrase de récupération ni la clé privée de votre portefeuille dans Tezos Baker.** Conservez l’adresse du délégué dans votre portefeuille. N’envoyez aucun XTZ à l’adresse de la clé de consensus. Avant de signer, vérifiez toujours le compte, le réseau et l’opération dans Temple.

## Vérifier la participation de votre baker

Le message **Baker en service** confirme que le processus a démarré. Le réseau peut mettre du temps à vous attribuer une première tâche. Dans **Baker → Activité de l’adresse**, recherchez une attestation portant sur un bloc dont le numéro est supérieur à celui relevé au démarrage. Une attestation plus ancienne peut provenir d’une session précédente.

Si un service s’arrête, cliquez sur **Ouvrir le journal**. Relevez le nom du service, le code de sortie ou le signal reçu et le conseil affiché. Préservez l’historique des signatures. Ne partagez ni journaux complets, ni mots de passe, ni fichiers de portefeuille.

Gardez l’ordinateur branché et connecté à Internet. La fonction **Gestion de la veille** aide à éviter la mise en veille en cas d’inactivité. Rabattre l’écran d’un ordinateur portable peut interrompre le nœud. Pour arrêter tous les services gérés par l’application, choisissez **Arrêter et quitter**.

## Tableau de bord et récompenses

**À partir de la version 0.2.2**, ouvrez **Vue d’ensemble**. La vue simple indique la prochaine tâche connue, les attestations et la participation au DAL. La vue avancée détaille les services, les événements récents et le vote Liquidity Baking du baker en cours d’exécution. Les graphiques du processeur et de la mémoire couvrent tout l’ordinateur. Leur historique s’efface quand vous quittez l’application.

**L’historique des récompenses est désactivé par défaut.** Si vous l’activez, l’application envoie à TzKT l’adresse publique du délégué pour le réseau choisi. Vous pouvez le désactiver dans Vue d’ensemble ou Réglages. Le baker fonctionne sans cette option.

Choisissez 24 heures, 7 jours ou 30 jours. Chaque cycle compte à sa date de fin. Le graphique indique les récompenses brutes avant les paiements aux délégants. Il exclut la part des autres stakers, les frais de transaction et les pénalités. Si aucun cycle ne s’est terminé sur la période choisie, le total est nul.

## Événements et notifications

**À partir de la version 0.3.2**, ouvrez **Événements** pour le réseau et le baker sélectionnés. Cliquez sur la cloche pour lire les notifications.

1. Le **Calendrier** indique les tâches des 16 prochains blocs et la fin du cycle et de la période de vote. Les horaires sont approximatifs et affichés dans votre fuseau horaire. Un tour de réserve permet au baker de produire le bloc si nécessaire.
2. Les **Notifications** restent sur cet ordinateur. Dans les **Réglages** de la section Événements, activez les **Notifications système**, choisissez les types d’événements et cliquez sur **Envoyer un test**. Gardez l’application ouverte. Une alerte signale un espace disque libre de 10 Gio ou moins.
3. Le **Bilan quotidien** couvre la journée en cours ou la veille. La durée d’activité du baker se limite à la période observée. Un tiret indique une donnée indisponible. Les gains sont comptés le jour où le cycle se termine. Les données sur les gains et les délégants nécessitent des autorisations distinctes pour consulter TzKT.
4. Programmez un **Rappel de paiement** une seule fois, chaque jour ou tous les 7, 14 ou 30 jours. Vérifiez les montants dans **Paiements**. Le rappel ne déclenche aucun transfert.

Lorsqu’une activation de protocole est prévue, vérifiez la compatibilité de votre version d’Octez. En cas de doute, ouvrez **Mises à jour**. La seule disponibilité d’une nouvelle version d’Octez ne garantit pas la compatibilité.

## Revenus et historique des récompenses

**À partir de la version 0.2.8**, ouvrez **Revenus** et choisissez 7, 30 ou 60 jours. Cette page utilise la même autorisation TzKT que la vue d’ensemble. Sélectionnez un cycle terminé pour voir le détail des récompenses brutes et votre participation aux créneaux d’attestation attribués.

Pour chaque cycle, l’application divise les récompenses de votre propre mise par son montant sur ce cycle. Elle additionne ces pourcentages sans capitalisation ni annualisation. Les récompenses manquées pour les blocs, les attestations et le DAL incluent la part des stakers externes et apparaissent séparément.

Cliquez sur **Exporter en CSV** pour enregistrer la période choisie. Le fichier contient le réseau, l’adresse publique du baker, les dates de fin en UTC et les montants en mutez (1 XTZ = 1 000 000 mutez).

## Délégants et stakers

**À partir de la version 0.3.0**, ouvrez **Délégants**. Choisissez **Charger les participants** pour autoriser l’application à communiquer à TzKT l’adresse publique de votre baker pour ce réseau. Cette autorisation est indépendante de celles des revenus et des paiements. Quand l’application fonctionne et que le nœud est synchronisé, la liste est actualisée toutes les 15 minutes.

Choisissez 7, 30 ou 60 jours. L’historique commence au premier relevé enregistré sur cet ordinateur. Une adresse peut figurer parmi les délégants et les stakers, mais elle ne compte qu’une fois dans le total. Sélectionnez une adresse pour consulter les soldes et les paiements enregistrés sur cet ordinateur. Le montant à payer peut inclure des sommes déjà réservées pour un paiement.

Le fichier **CSV** comprend tous les participants actuels et anciens de l’historique local, même si vous avez filtré le tableau. Pour vérifier un transfert, ouvrez **Paiements**. La consultation et l’export ne nécessitent aucune signature.

## Votes sur le protocole

**À partir de la version 0.3.1**, ouvrez **Gouvernance** après la synchronisation du nœud. Consultez la phase, le temps restant estimé, les résultats et votre poids de vote au début de la période sans connecter de portefeuille. Le vote sur Liquidity Baking se règle séparément.

1. Soutenez une proposition déjà publiée pendant la phase de proposition. En exploration et en promotion, votez pour, contre ou abstenez-vous. Le vote est fermé pendant la pause et l’adoption.
2. Pour signer, utilisez un délégué `tz1` actif disposant de droits de vote sous le protocole 026. Comparez le hachage complet à celui publié par les développeurs. Vérifiez le réseau, le délégué, la période et le choix dans l’application et dans Temple pour Chrome. Mainnet exige une confirmation supplémentaire. Annulez si seuls des octets apparaissent ou si les données diffèrent.
3. Revenez dans **Gouvernance** et actualisez les données. En cas de doute, vérifiez le hachage de l’opération sur le réseau choisi. L’application ne renvoie jamais le vote automatiquement. Effacer la trace locale n’annule pas un vote enregistré sur la chaîne.

## Staking externe et commissions

**À partir de la version 0.2.3**, ouvrez **Baker → Staking externe** une fois le nœud synchronisé. Cette étape est facultative dans l’assistant. Les nouveaux bakers peuvent laisser le staking externe désactivé. Le désactiver par la suite ne bloque pas la délégation et ne restitue pas les fonds déjà mis en jeu par des tiers.

1. Vérifiez les paramètres actifs et les changements en attente. Pour accepter le staking externe, sélectionnez **Modifier → Public**. Choisissez un plafond en multiples de votre propre mise et le pourcentage des **récompenses** des autres stakers que vous conservez. Vérifiez la capacité restante estimée.
2. Sélectionnez **Vérifier dans Temple**. Dans Chrome, vérifiez le réseau, le compte du délégué et les deux valeurs. Une seule opération `set_delegate_parameters` de **0 XTZ vers votre propre compte** doit apparaître, avec des frais de réseau. Mainnet exige une confirmation supplémentaire. Ne saisissez jamais votre phrase de récupération dans l’application.
3. Après confirmation, consultez le cycle d’activation indiqué par le nœud local. Les paramètres précédents restent en vigueur jusque-là.

La **commission de délégation** est enregistrée sur votre ordinateur. Modifier ce taux ne déclenche aucune opération sur le réseau. Le tableau de bord affiche les récompenses avant les paiements.

## Paiements aux délégants

**À partir de la version 0.2.4**, l’application calcule automatiquement les paiements pour les cycles terminés. **Vous validez chaque lot dans Temple.** Le réseau distribue séparément les récompenses de staking. Faites un premier essai sur Shadownet.

1. Une fois le nœud synchronisé et le délégué actif, ouvrez **Paiements**. Enregistrez ici ou dans **Baker** la commission de délégation (de 0 à 100 %, avec deux décimales au maximum). Indiquez 0 % si vous ne prélevez aucune commission. Le taux en vigueur s’applique à chaque nouveau calcul, y compris pour les cycles antérieurs. Les montants déjà enregistrés restent inchangés.
2. **Vérifiez les paiements antérieurs.** Sauvegardez le profil avant toute migration. Le registre local ne détecte pas les paiements effectués depuis une autre application ou un autre ordinateur. Indiquez le premier cycle impayé. Le dernier cycle terminé est proposé par défaut. Vous pouvez choisir parmi les 60 derniers cycles terminés.
3. Réglez le **Paiement minimum** (1 XTZ par défaut). Les montants inférieurs se cumulent par bénéficiaire. Autorisez séparément l’envoi de l’adresse publique du baker et des empreintes des paiements à TzKT pour ce réseau, puis sélectionnez **Activer le calcul**.
4. Vérifiez la **Répartition** du cycle et les soldes **À payer**. L’application répartit les récompenses de délégation au prorata des soldes délégués au moment de l’instantané du cycle, y compris la part du solde liquide du baker. Elle déduit votre commission de chaque part externe. Effectuez et consignez les paiements aux contrats KT1 manuellement en dehors de l’application.
5. Sélectionnez **Vérifier les paiements**. Vérifiez le réseau, l’expéditeur, chaque bénéficiaire, les montants et le total du lot (40 bénéficiaires au maximum). Confirmez que ces paiements n’ont pas déjà été effectués. Sélectionnez **Ouvrir Temple** et revérifiez les informations dans Chrome avant de signer avec le portefeuille du délégué. La clé de consensus n’est pas nécessaire. Prévoyez les frais de réseau et les éventuels frais d’allocation de compte. Mainnet exige une confirmation supplémentaire.
6. Dans **Historique des paiements**, attendez le statut **Payé**. Le statut **Envoyé** indique que Temple a renvoyé une empreinte. L’application vérifie l’opération auprès de TzKT et du nœud local. Pour exporter tout le tableau, cliquez sur **CSV** et choisissez un dossier. Les montants sont en mutez (1 XTZ = 1 000 000 mutez).

**En cas de doute, ne renvoyez pas le paiement.** Laissez le calcul actif pour la vérification. Vérifiez les demandes ouvertes, l’historique de Temple et les opérations du réseau sélectionné. S’il manque l’empreinte de l’opération, saisissez uniquement celle de ce lot. Si l’empreinte est connue, la vérification reste obligatoire même en cas d’échec.

Seul un lot sans empreinte peut être débloqué manuellement. Attendez au moins 10 minutes après la demande. Fermez les demandes ouvertes et assurez-vous que le paiement n’a abouti ni dans Temple ni sur la chaîne. Cochez alors la case, saisissez `NOT_PAID` et sélectionnez **Débloquer le lot**. Le verrouillage ne prend pas fin automatiquement. Une erreur peut entraîner un double paiement.

## Watchdog et Telegram

**À partir de la version 0.2.5**, ouvrez **Watchdog** sur le réseau choisi. La surveillance est désactivée par défaut.

1. Activez **Surveillance** pour repérer les pannes de services, les attestations manquées, le manque d’espace disque et les paiements à vérifier.
2. Avec **Rétablissement automatique**, l’application peut redémarrer le nœud DAL en cas de panne ou le nœud Tezos si sa hauteur reste bloquée alors que le réseau progresse. La reprise de la signature exige une autorisation distincte.
3. Démarrez le baker avec le déverrouillage automatique du signataire local. Vérifiez qu’aucun autre baker ne peut signer pour ce délégué, même après un redémarrage. Cliquez sur **Autoriser pour cette session**. Mainnet exige une confirmation supplémentaire. L’arrêt manuel du baker ou la fermeture de l’application révoque cette autorisation. Si la reprise est bloquée, consultez le journal et préservez l’historique des signatures.

### Recevoir les alertes dans une conversation privée sur Telegram

1. Envoyez `/newbot` à [@BotFather](https://t.me/BotFather). Ouvrez votre nouveau bot et appuyez sur **Démarrer**.
2. Pour une conversation privée, utilisez votre identifiant numérique Telegram. Dans [Telegram Desktop](https://desktop.telegram.org/), ouvrez **Paramètres → Avancé → Exporter les données Telegram**. Sélectionnez uniquement les informations du compte et le format JSON. Ouvrez `result.json` sur votre ordinateur et copiez le nombre `user_id` sous `personal_information`. Gardez ce fichier confidentiel.
3. Dans **Watchdog → Connecter Telegram**, saisissez le jeton du bot et l’identifiant de la conversation. Autorisez leur enregistrement et l’envoi des alertes pour ce réseau. Cliquez sur **Tester et enregistrer** et vérifiez que le message arrive dans la bonne conversation. Évitez de faire apparaître le jeton dans une adresse web, une capture d’écran ou un message à un autre bot.

Laissez la **Surveillance** activée pour recevoir les alertes automatiques. Le jeton et l’identifiant sont conservés dans le trousseau macOS ou dans Secret Service sous Linux. Telegram reçoit le nom du réseau et le texte de l’alerte. La conversation ne permet ni de piloter le baker ni de valider des paiements. Pour envoyer des alertes, l’application doit rester ouverte et l’ordinateur actif et connecté.

## Mises à jour

**À partir de la version 0.2.6**, ouvrez **Mises à jour** dans le menu latéral. Chaque réseau a ses propres réglages. L’application est commune aux deux réseaux.

1. Cliquez sur **Vérifier maintenant** ou activez **Vérifier chaque jour** pour consulter GitHub Releases au démarrage puis toutes les 24 heures tant que l’application reste ouverte. Pour recevoir uniquement les versions stables, laissez l’option des versions de test désactivée. Vous pouvez activer le téléchargement en arrière-plan séparément.
2. Si nécessaire, cliquez sur **Télécharger**. Une fois le paquet vérifié, attendez la confirmation des opérations en cours dans Temple puis arrêtez le baker et le nœud. Cliquez sur **Installer…**, vérifiez la version et confirmez. Sous Linux, autorisez l’installation dans la fenêtre du système. Quittez l’application et relancez-la depuis le Finder ou le menu des applications. Si une installation manuelle est requise, cliquez sur **Afficher le paquet** avant de quitter.
3. Cliquez sur **Mettre à jour Octez** ou activez **Mettre à jour Octez automatiquement**. Seule la copie gérée par le profil actif sera mise à jour une fois les services arrêtés. Les versions 0.2.6 à 1.0.0 de Tezos Baker proposent Octez 26.1. Chaque version de l’application définit la version d’Octez compatible. Les installations externes restent intactes.

L’application compare la somme SHA-256 du paquet aux métadonnées de GitHub et au fichier `SHA256SUMS.txt`. Les deux proviennent du même dépôt et ne fournissent aucune signature indépendante de l’éditeur. La version macOS ne porte pas de signature Apple Developer ID. Après la mise à jour, vérifiez les versions installées et démarrez le nœud quand vous le souhaitez.

## Diagnostic

**À partir de la version 0.2.7**, ouvrez **Diagnostic** dans le menu latéral. L’application effectue les contrôles au démarrage, toutes les 30 secondes et après une mise à jour d’Octez, même si Watchdog est désactivé.

1. Cliquez sur **Vérifier maintenant** pour actualiser les résultats. En cas d’attestation manquée, une panne observée au même moment peut fournir un indice. La cause peut être différente.
2. Si le bouton **Réparer automatiquement** apparaît, cliquez dessus, vérifiez l’action proposée et confirmez. L’application peut relancer un nœud Tezos ou DAL arrêté de façon inattendue ou rétablir la protection contre la mise en veille selon vos réglages. Elle respecte les arrêts manuels. Le diagnostic ne démarre jamais le baker et n’autorise aucune signature. Pour un rétablissement sans intervention, configurez [Watchdog](#watchdog-et-telegram) séparément.
3. Cliquez sur **Enregistrer le rapport** et choisissez un dossier. Le fichier JSON reste sur votre ordinateur. Il ne contient ni adresses de portefeuille, ni clés, ni mots de passe, ni chemins de fichiers, ni journaux bruts. Vérifiez-le avant de le partager.

## Votre validateur fonctionne déjà sur une autre machine ?

Commencez par le mode de suivi. Cette version ne permet pas de migrer un baker actif. Si deux bakers signent pour le même délégué, vous risquez des pénalités. Consultez la [documentation d’Octez](https://octez.tezos.com/docs/introduction/howtorun.html) avant de préparer une migration.

## Compilation

Le projet utilise Go 1.27.5, Node.js 24 et Python 3. La création des paquets Linux nécessite aussi `dpkg-deb`. L’interface utilise WebKitGTK sous Linux et Cocoa avec WKWebView sous macOS.

Ouvrez un terminal dans le dossier du projet. Après l’installation des dépendances, exécutez `npm run build` avant les commandes Go. Cette étape crée le dossier `ui/dist`, dont Go intègre le contenu à l’application.

```sh
npm ci
npm run check
npm test
npm run build
go mod verify
go test -buildvcs=false ./...
python3 scripts/package.py --target macos
# Pour créer les paquets Debian, remplacez --target macos par --target linux.
```

Les paquets se trouvent dans `release/`. Consultez aussi le [guide complet en russe](GUIDE.ru.md), les [prérequis par système en russe](PLATFORMS.md), les [résultats des tests en russe](TESTS.md) et les [licences des composants tiers](../THIRD_PARTY_NOTICES.txt).

[← Présentation du projet](../README.md)
