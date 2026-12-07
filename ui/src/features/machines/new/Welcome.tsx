import { AddIcon, Button, EmptyState } from "../../../kit";
import { useTemplates } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { templateDescription } from "./NewMachine";
import s from "./NewMachine.module.css";

/**
 * In the details' place while there are no Machines: what Cago is for, and
 * the way to the first Machine, blank or from a Template.
 */
export function Welcome({
  blocked,
  onNewMachine,
}: {
  /** Creating is off (cagod is of another version). */
  blocked: boolean;
  onNewMachine: (template: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const templates = useTemplates();
  const list = templates.data?.templates ?? [];
  return (
    <section aria-label={t("machines.welcome.title")} className={s.welcome}>
      <EmptyState title={t("machines.welcome.title")}>
        <p>{t("machines.welcome.text")}</p>
      </EmptyState>
      <div>
        <Button
          variant="primary"
          icon={<AddIcon size="sm" />}
          disabled={blocked}
          onClick={() => {
            onNewMachine("");
          }}
        >
          {t("machines.welcome.create")}
        </Button>
      </div>
      {list.length > 0 && (
        <>
          <p>{t("machines.welcome.templates")}</p>
          <div className={s.templates}>
            {list.map((tpl) => (
              <div key={tpl.name} className={s.template}>
                <Button
                  disabled={blocked}
                  onClick={() => {
                    onNewMachine(tpl.name);
                  }}
                >
                  {tpl.name}
                </Button>
                <span>{templateDescription(tpl, i18n.language)}</span>
              </div>
            ))}
          </div>
        </>
      )}
    </section>
  );
}
