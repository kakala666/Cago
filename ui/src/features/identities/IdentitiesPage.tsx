import { useState } from "react";
import {
  AddIcon,
  Button,
  Callout,
  EmptyState,
  List,
  ListPane,
  ListRow,
  MasterDetail,
} from "../../kit";
import { useIdentities, useWritesBlocked } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { IdentityPage } from "./IdentityPage";
import { NewIdentity } from "./NewIdentity";

export interface IdentitiesPageProps {
  /** The selected Identity's name, from the address. */
  selected: string | undefined;
  /** Selects an Identity, or none. */
  onSelect: (name: string | undefined) => void;
  /** Goes to a Machine's page. */
  onOpenMachine: (name: string) => void;
}

/** The Identities beside the selected one's details. */
export function IdentitiesPage({ selected, onSelect, onOpenMachine }: IdentitiesPageProps) {
  const { t } = useTranslation();
  const identities = useIdentities();
  const writesBlocked = useWritesBlocked();
  const [creating, setCreating] = useState(false);

  const all = identities.data ?? [];
  let body;
  if (identities.isPending) {
    body = null;
  } else if (identities.isError) {
    body = (
      <Callout tone="error" title={t("identities.loadFailed")}>
        {identities.error.message}
      </Callout>
    );
  } else if (all.length === 0) {
    body = (
      <EmptyState title={t("identities.empty")}>
        <p>{t("identities.emptyHint")}</p>
      </EmptyState>
    );
  } else {
    body = (
      <List
        label={t("identities.listLabel")}
        items={all}
        getKey={(i) => i.name}
        selectedKey={selected}
        onSelect={onSelect}
        renderRow={(i) => <ListRow title={i.name} details={[i.description || undefined]} />}
      />
    );
  }

  const list = (
    <ListPane
      title={t("identities.title")}
      count={identities.isSuccess ? all.length : undefined}
      aside={
        <Button
          icon={<AddIcon size="sm" />}
          disabled={writesBlocked}
          onClick={() => {
            setCreating(true);
          }}
        >
          {t("identities.new.new")}
        </Button>
      }
    >
      {body}
      <NewIdentity open={creating} onOpenChange={setCreating} onCreated={onSelect} />
    </ListPane>
  );

  return (
    <MasterDetail
      list={list}
      detail={
        <IdentityPage
          name={selected}
          identities={identities.data}
          onDeleted={() => {
            onSelect(undefined);
          }}
          onOpenMachine={onOpenMachine}
        />
      }
    />
  );
}
