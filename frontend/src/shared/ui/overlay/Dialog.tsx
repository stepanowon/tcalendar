import { ModalLayer, type ModalLayerProps } from './ModalLayer';

export type DialogProps = Omit<ModalLayerProps, 'layout'>;
export type SheetProps = Omit<ModalLayerProps, 'layout'> & {
  /** 좁은 화면에서 전체 화면 시트로 연다(등록·수정, 6.8절). 기본은 아래서 올라오는 시트 */
  fullScreen?: boolean;
};
export type PanelProps = Omit<ModalLayerProps, 'layout' | 'size'>;

/** 가운데 모달 대화상자. role=dialog, aria-modal, 포커스 가둠, Esc 닫기, 닫으면 연 요소로 포커스 복귀, 배경 스크롤 잠금. */
export function Dialog(props: DialogProps) {
  return <ModalLayer {...props} layout="center" />;
}

/** 좁은 화면(1024px 미만)에서 아래서 올라오는(또는 전체 화면) 시트, 넓은 화면에서는 가운데 대화상자. */
export function Sheet({ fullScreen = false, ...props }: SheetProps) {
  return <ModalLayer {...props} layout={fullScreen ? 'fullSheet' : 'sheet'} />;
}

/** 넓은 화면에서 오른쪽 패널, 좁은 화면에서 전체 화면 시트(상세, 6.8절). */
export function Panel(props: PanelProps) {
  return <ModalLayer {...props} layout="panel" />;
}
