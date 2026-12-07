import { Callout, EmptyState, List, ListPane, ListRow, MasterDetail, Tag } from "../../kit";
import { useTemplates } from "../../lib/api";
import { useDescription, useTranslation } from "../../lib/i18n";
import { TemplatePage } from "./TemplatePage";

export interface TemplatesPageProps {
  /** The selected Template's name, from the address. */
  selected: string | undefined;
  onSelect: (name: string) => void;
  /** Opens the new-machine wizard with the Template chosen. */
  onNewMachine: (template: string) => void;
}

/** The Templates beside the selected one's configuration. */
export function TemplatesPage({ selected, onSelect, onNewMachine }: TemplatesPageProps) {
  const { t } = useTranslation();
  const describe = useDescription();
  const templates = useTemplates();

  const all = templates.data?.templates ?? [];
  let body;
  if (templates.isPending) {
    body = null;
  } else if (templates.isError) {
    body = (
      <Callout tone="error" title={t("templates.loadFailed")}>
        {templates.error.message}
      </Callout>
    );
  } else {
    body = (
      <>
        {templates.data.problems.length > 0 && (
          <Callout tone="warning" title={t("templates.problems")}>
            {templates.data.problems.map((p) => (
              <p key={p.name}>
                {p.name}: {p.message}
              </p>
            ))}
          </Callout>
        )}
        {all.length === 0 ? (
          <EmptyState title={t("templates.empty")} />
        ) : (
          <List
            label={t("templates.listLabel")}
            items={all}
            getKey={(tpl) => tpl.name}
            selectedKey={selected}
            onSelect={onSelect}
            renderRow={(tpl) => (
              <ListRow
                title={tpl.name}
                aside={tpl.builtIn ? <Tag>{t("templates.builtIn")}</Tag> : undefined}
                details={[describe(tpl.description, tpl.descriptionZh) || undefined]}
              />
            )}
          />
        )}
      </>
    );
  }

  return (
    <MasterDetail
      list={
        <ListPane title={t("templates.title")} count={templates.isSuccess ? all.length : undefined}>
          {body}
        </ListPane>
      }
      detail={
        <TemplatePage
          name={selected}
          templates={templates.data?.templates}
          onNewMachine={onNewMachine}
        />
      }
    />
  );
}
