'use client';

import { useState } from 'react';
import { messageForError } from '@/shared/messages';
import { Button, OwnershipBadge, ReadOnlyLabel, useToast } from '@/shared/ui';
import type { Category } from '../api/categoryApi';
import { useRenameCategory } from '../hooks/useCategories';
import {
  categoryCountLabel,
  categoryLabels,
  categoryListHeading,
  deleteAria,
  renameAria,
} from '../labels';
import { CategoryNameForm } from './CategoryNameForm';

export type CategoryListProps = {
  categories: Category[];
  /** 삭제 버튼을 눌렀을 때 */
  onDelete: (category: Category) => void;
};

/**
 * 내 카테고리 목록(와이어프레임 5.11절 ④~⑦). '기본'에는 이름 수정·삭제 버튼을 렌더하지 않는다(AC-12, BR-10).
 * 이름을 수정하는 동안 다른 행의 수정·삭제는 막는다.
 */
export function CategoryList({ categories, onDelete }: CategoryListProps) {
  const [editingId, setEditingId] = useState<string | null>(null);
  const rename = useRenameCategory();
  const toast = useToast();

  return (
    <section aria-labelledby="category-list-heading" className="space-y-2">
      <h2 id="category-list-heading" className="text-base font-semibold text-text-primary">
        {categoryListHeading(categories.length)}
      </h2>
      <ul aria-label={categoryLabels.listLabel} className="divide-y divide-border-subtle">
        {categories.map((c) => (
          <li key={c.id} className="py-3">
            {editingId === c.id ? (
              <div className="flex items-start gap-2">
                <span aria-hidden="true" className="mt-2 sm:mt-2.5">
                  <OwnershipBadge kind="own" name={c.initial} />
                </span>
                <div className="min-w-0 flex-1">
                  <CategoryNameForm
                    label={categoryLabels.renameField}
                    hideLabel
                    autoFocus
                    initialName={c.name}
                    submitLabel={categoryLabels.save}
                    pendingLabel={categoryLabels.saving}
                    onCancel={() => setEditingId(null)}
                    onOtherError={(err) => toast.error(messageForError(err))}
                    onSubmit={async (name) => {
                      // 같은 이름 그대로면 서버를 부르지 않는다. 대소문자만 바꾸는 것은 보낸다(Q-85)
                      if (name !== c.name) {
                        await rename.mutateAsync({ id: c.id, name });
                        toast.success(categoryLabels.renamed);
                      }
                      setEditingId(null);
                    }}
                  />
                </div>
              </div>
            ) : (
              <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                <span aria-hidden="true">
                  <OwnershipBadge kind="own" name={c.initial} />
                </span>
                <span className="min-w-0 flex-1 basis-32 wrap-anywhere font-medium text-text-primary">
                  {c.name}
                </span>
                <span className="text-sm text-text-secondary">
                  {categoryCountLabel(c.scheduleCount)}
                </span>
                {c.isDefault ? (
                  <span className="flex basis-full items-center gap-2 text-sm text-text-secondary sm:basis-auto">
                    <ReadOnlyLabel />
                    <span>{categoryLabels.protectedNote}</span>
                  </span>
                ) : (
                  <span className="flex gap-2">
                    <Button
                      size="sm"
                      aria-label={renameAria(c)}
                      disabled={editingId !== null}
                      onClick={() => setEditingId(c.id)}
                    >
                      {categoryLabels.rename}
                    </Button>
                    <Button
                      size="sm"
                      variant="dangerOutline"
                      aria-label={deleteAria(c)}
                      disabled={editingId !== null}
                      onClick={() => onDelete(c)}
                    >
                      {categoryLabels.remove}
                    </Button>
                  </span>
                )}
              </div>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
