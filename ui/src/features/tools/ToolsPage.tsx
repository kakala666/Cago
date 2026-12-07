import {
  Callout,
  CellGroup,
  EmptyState,
  List,
  ListPane,
  ListRow,
  MasterDetail,
  Tag,
} from "../../kit";
import { useTools } from "../../lib/api";
import { useDescription, useTranslation } from "../../lib/i18n";
import { ToolPage } from "./ToolPage";

export interface ToolsPageProps {
  /** The selected Tool's name, from the address. */
  selected: string | undefined;
  onSelect: (name: string) => void;
  /** Goes to a Machine's page. */
  onOpenMachine: (name: string) => void;
}

/** The Tools beside the selected one's details. */
export function ToolsPage({ selected, onSelect, onOpenMachine }: ToolsPageProps) {
  const { t } = useTranslation();
  const describe = useDescription();
  const tools = useTools();

  const all = tools.data?.tools ?? [];
  let body;
  if (tools.isPending) {
    body = null;
  } else if (tools.isError) {
    body = (
      <Callout tone="error" title={t("tools.loadFailed")}>
        {tools.error.message}
      </Callout>
    );
  } else {
    body = (
      <>
        {tools.data.problems.length > 0 && (
          <Callout tone="warning" title={t("tools.problems")}>
            {tools.data.problems.map((p) => (
              <p key={p.name}>
                {p.name}: {p.message}
              </p>
            ))}
          </Callout>
        )}
        {all.length === 0 ? (
          <EmptyState title={t("tools.empty")} />
        ) : (
          <List
            label={t("tools.listLabel")}
            items={all}
            getKey={(tool) => tool.name}
            selectedKey={selected}
            onSelect={onSelect}
            renderRow={(tool) => (
              <ListRow
                title={tool.name}
                aside={
                  (tool.default || tool.preinstalled) && (
                    <CellGroup>
                      {tool.default && <Tag>{t("tools.default")}</Tag>}
                      {tool.preinstalled && <Tag>{t("tools.preinstalled")}</Tag>}
                    </CellGroup>
                  )
                }
                details={[describe(tool.description, tool.descriptionZh) || undefined]}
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
        <ListPane title={t("tools.title")} count={tools.isSuccess ? all.length : undefined}>
          {body}
        </ListPane>
      }
      detail={<ToolPage name={selected} tools={tools.data?.tools} onOpenMachine={onOpenMachine} />}
    />
  );
}
