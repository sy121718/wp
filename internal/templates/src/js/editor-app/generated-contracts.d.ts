// 由 go run ./cmd/workbench-contracts 生成，请勿手改。
import type { PaletteSpec, AlignedRepeaterSpec, MotionChoices } from '../../../../../pkg/builder/editor/src/js/editor/contracts.generated.d.ts';

export declare const motionChoices: { [K in keyof MotionChoices]: MotionChoices[K][] };
export declare const paletteSpec: PaletteSpec;
export declare const alignedRepeaters: Record<string, AlignedRepeaterSpec>;
