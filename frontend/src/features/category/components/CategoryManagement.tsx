'use client';

import { useState } from 'react';
import { messageForError } from '@/shared/messages';
import { EmptyState, ErrorState, Loading, useToast } from '@/shared/ui';
import type { Category } from '../api/categoryApi';
import { useCategories, useCreateCategory } from '../hooks/useCategories';
import { categoryLabels } from '../labels';
import { CategoryList } from './CategoryList';
import { CategoryNameForm } from './CategoryNameForm';
import { DeleteCategoryDialog } from './DeleteCategoryDialog';

function CategoryManagementBody() {
  const query = useCategories();
  const create = useCreateCategory();
  const toast = useToast();
  const [deleting, setDeleting] = useState<Category | null>(null);
  const categories = query.data;

  return (
    <div className="mx-auto w-full max-w-3xl space-y-6">
      <h1 className="text-xl font-semibold text-text-primary">{categoryLabels.heading}</h1>

      <CategoryNameForm
        label={categoryLabels.newCategory}
        submitLabel={categoryLabels.add}
        pendingLabel={categoryLabels.adding}
        onOtherError={(err) => toast.error(messageForError(err))}
        onSubmit={async (name) => {
          await create.mutateAsync(name);
          toast.success(categoryLabels.added);
        }}
      />

      {query.isPending ? <Loading lines={4} /> : null}
      {query.isError ? (
        <ErrorState message={categoryLabels.loadFailed} onRetry={() => void query.refetch()} />
      ) : null}
      {categories ? (
        <>
          <CategoryList categories={categories} onDelete={setDeleting} />
          {categories.every((c) => c.isDefault) ? (
            <EmptyState message={categoryLabels.empty} />
          ) : null}
        </>
      ) : null}

      {deleting ? (
        <DeleteCategoryDialog
          key={deleting.id}
          category={deleting}
          onClose={() => setDeleting(null)}
        />
      ) : null}
    </div>
  );
}

/** SCR-11 카테고리 관리. 토스트는 로그인 후 레이아웃의 ToastProvider가 제공한다. */
export function CategoryManagement() {
  return <CategoryManagementBody />;
}
