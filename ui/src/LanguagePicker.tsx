import { useState } from "react";
import { ArrowRight, Check, Power, TriangleAlert } from "lucide-react";
import { Layers } from "./Layers";
import { type Language, languages } from "./ru";
import { en, ru } from "./wizardText";
import { es } from "./wizardEs";
import { fr } from "./wizardFr";
import { ja } from "./wizardJa";
import "./language.css";

const choices = {
  en: {
    title: "Choose your language",
    hint: "You can change it later in the top bar.",
    welcome: "Welcome",
    failed:
      "Couldn’t save your language. Check that you can write to the settings folder and try again.",
    next: en.next,
    exit: en.exit,
  },
  es: {
    title: "Elige tu idioma",
    hint: "Puedes cambiarlo después en la barra superior.",
    welcome: "Te damos la bienvenida",
    failed:
      "No se pudo guardar el idioma. Comprueba los permisos de escritura de la carpeta de configuración e inténtalo de nuevo.",
    next: es.next,
    exit: es.exit,
  },
  fr: {
    title: "Choisissez votre langue",
    hint: "Vous pourrez la modifier dans la barre du haut.",
    welcome: "Bienvenue",
    failed:
      "Impossible d’enregistrer la langue. Vérifiez les droits d’écriture du dossier de configuration et réessayez.",
    next: fr.next,
    exit: fr.exit,
  },
  ja: {
    title: "言語を選んでください",
    hint: "言語は後から画面上部で変更できます。",
    welcome: "ようこそ",
    failed:
      "言語を保存できませんでした。設定フォルダへの書き込み権限を確認し、もう一度お試しください。",
    next: ja.next,
    exit: ja.exit,
  },
  ru: {
    title: "Выберите язык",
    hint: "Позже его можно сменить в верхней панели.",
    welcome: "Добро пожаловать",
    failed:
      "Не удалось сохранить язык. Проверьте права на запись в папку настроек и попробуйте ещё раз.",
    next: ru.next,
    exit: ru.exit,
  },
};

export function LanguagePicker({
  initial,
  busy,
  send,
}: {
  initial: Language;
  busy: boolean;
  send: (
    cmd: string,
    value?: string,
    onError?: (message: string) => void,
  ) => Promise<boolean>;
}) {
  const [selected, select] = useState(initial);
  const [error, setError] = useState(false);
  const t = choices[selected];
  return (
    <main className="langPage" lang={selected}>
      <div className="langCard">
        <div className="langBanner">
          <div className="wizLogo">
            <img src="/logo.svg" alt="" />
            Tezos Baker
          </div>
          <Layers active={false} />
          <span aria-live="polite">{t.welcome}</span>
        </div>
        <form
          className="langForm"
          onSubmit={(event) => {
            event.preventDefault();
            if (busy) return;
            setError(false);
            void send("language", selected, () => setError(true));
          }}
        >
          <h1 id="chooseLanguage">{t.title}</h1>
          <p>{t.hint}</p>
          <fieldset aria-labelledby="chooseLanguage" disabled={busy}>
            {(Object.keys(choices) as Language[]).map((code) => (
              <label
                lang={code}
                key={code}
                className={selected === code ? "chosen" : ""}
              >
                <input
                  type="radio"
                  name="language"
                  value={code}
                  checked={selected === code}
                  onChange={() => {
                    select(code);
                    setError(false);
                  }}
                />
                <span aria-hidden="true">{code.toUpperCase()}</span>
                {languages[code]}
                <i aria-hidden="true">{selected === code && <Check />}</i>
              </label>
            ))}
          </fieldset>
          {error && (
            <p className="langError" role="alert">
              <TriangleAlert aria-hidden="true" />
              {t.failed}
            </p>
          )}
          <div className="langActions">
            <button
              type="button"
              disabled={busy}
              onClick={() => void send("quit")}
            >
              <Power aria-hidden="true" />
              {t.exit}
            </button>
            <button className="primary" type="submit" disabled={busy}>
              {t.next}
              <ArrowRight aria-hidden="true" />
            </button>
          </div>
        </form>
      </div>
    </main>
  );
}
