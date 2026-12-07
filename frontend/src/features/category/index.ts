// category 기능의 공개 진입점(DEP-08). schedule·calendar·sharing이 이것만 가져온다.
export { CategoryManagement } from './components/CategoryManagement';
export { CategorySelect } from './components/CategorySelect';
export type { CategorySelectProps } from './components/CategorySelect';
export { useCategories } from './hooks/useCategories';
export type { Category } from './api/categoryApi';
