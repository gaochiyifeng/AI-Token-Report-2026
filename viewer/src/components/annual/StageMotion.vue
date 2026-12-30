<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ art: string; paused: boolean }>()
const surface = ref<HTMLDivElement>()
const ready = ref(false)

type XY = [number, number]
type Stop = [number, number, number, number] // time fraction, x, y, degrees
interface Arm {
  rect: [number, number, number, number]
  path: string
  pivot: XY
  fade: [number, number, number, number]
  backdrop: [number, number, number, number, ...[number, string][]]
  seconds: number
  poses: Stop[]
}
// All coordinates refer to the unmirrored 1672 × 941 illustration. A palm,
// its fingers and its forearm are one rigid cutout. Never move the plate.
const arms: Record<string, Arm[]> = {
  glm: [
    {
      rect: [804, 260, 312, 282], pivot: [1034, 503], fade: [1020, 426, 1032, 476], seconds: 5.7,
      backdrop: [820, 375, 1070, 404, [0,'#23397a'], [.28,'#243b81'], [.56,'#34529e'], [.8,'#4765ac'], [1,'#95a7e6']],
      path: `M828 379 Q835 367 836 353 L858 330 Q858 319 865 318 L909 310 L929 301
        Q942 282 958 295 Q969 291 980 303 L1036 339 Q1068 359 1068 387 L1076 435
        Q1077 440 1067 449 L1070 495 L1008 516 L1005 461 Q1001 447 1000 427
        Q993 424 993 416 Q978 407 971 402 Q950 408 916 421 Q902 423 907 407
        Q912 396 931 390 L950 381 Q933 371 925 370 L902 410 Q891 425 880 417 L880 406
        L871 407 L858 370 L857 352 L850 358 Q841 385 828 379Z`,
      poses: [[0,0,0,0],[.22,-3,-6,1.4],[.36,-3,-6,1.4],[.61,0,0,0],[.8,-1,-3,.6],[1,0,0,0]]
    },
    {
      rect: [700, 520, 440, 302], pivot: [1087, 766], fade: [988, 665, 1054, 730], seconds: 5.7,
      backdrop: [727, 559, 992, 609, [0,'#38599c'], [.33,'#856e92'], [.45,'#8d7897'], [.62,'#616ba3'], [.89,'#6673ad'], [1,'#27265e']],
      path: `M727 565 Q728 553 752 564 L744 551 Q746 542 762 549 Q774 550 793 570
        Q802 558 868 606 Q890 601 902 608 L928 603 L884 590 Q862 581 872 568
        Q879 559 913 570 Q945 581 978 588 Q1000 595 1007 616 L1024 650 Q1039 659 1041 675
        L1086 717 L1112 745 L1059 802 L1034 781 L992 721 Q980 718 970 697
        Q914 672 865 662 L797 623 L765 596Z`,
      poses: [[0,0,0,0],[.12,0,0,0],[.36,3,4,-.95],[.47,3,4,-.95],[.72,0,0,0],[1,0,0,0]]
    }
  ],
  gpt: [
    {
      rect: [870, 484, 266, 144], pivot: [1094, 550], fade: [1048, 552, 1090, 552], seconds: 3.7,
      backdrop: [980, 530, 980, 595, [0,'#5c5050'], [.66,'#413f42'], [1,'#b29f87']],
      path: `M890 555 L906 543 L933 524 L974 514 L988 509 L1075 510 Q1085 509 1110 536 L1095 571
        L1070 546 Q1056 552 1038 556 L1008 561 Q969 593 964 580 Q966 566 990 558 Q1006 552 1001 541
        L975 540 L962 553 Q954 589 945 590 L947 560 L931 586 Q927 592 917 591 L937 548
        L951 535 L938 536 Q900 569 890 555Z`,
      poses: [[0,0,0,0],[.13,0,-1,2.3],[.21,0,0,0],[.35,0,-1,1.7],[.43,0,0,0],[.75,0,-1,2.6],[.84,0,0,0],[1,0,0,0]]
    },
    {
      rect: [704, 650, 358, 202], pivot: [1013, 779], fade: [941, 753, 985, 768], seconds: 4.6,
      backdrop: [765, 727, 942, 760, [0,'#9b8475'], [.41,'#9b816c'], [.54,'#4a4544'], [1,'#393638']],
      path: `M734 723 L756 700 L787 674 L843 673 Q852 670 860 676 L964 720 L976 714 L1042 741 L1006 823
        Q961 801 952 762 L937 757 Q899 758 871 741 L841 732 L799 744 Q777 773 772 767 L782 741
        L795 720 L769 737 Q742 763 734 753 L784 695 L766 710 Q747 731 734 723Z`,
      poses: [[0,0,0,0],[.15,0,0,0],[.29,-1,-1,2],[.39,0,0,0],[.56,0,-1,1.4],[.63,0,0,0],[.72,-1,-1,1.9],[.8,0,0,0],[1,0,0,0]]
    }
  ],
  claude: [{
    rect: [715, 502, 300, 280], pivot: [943, 721], fade: [860, 658, 912, 711], seconds: 5.6,
    backdrop: [781, 562, 941, 646, [0,'#5c303e'], [.59,'#723d4b'], [.83,'#97525a'], [1,'#6d2e37']],
    path: `M748 541 Q750 525 777 531 Q798 535 814 552 L837 559 Q854 561 901 626 L924 610
      Q941 602 944 617 L920 648 L948 674 L961 707 Q925 742 901 744 L858 685
      Q840 685 833 670 Q816 686 796 660 L793 645 Q781 652 771 643 Q739 648 741 637
      Q750 612 788 613 L797 611 Q795 584 781 574 L752 550Z`,
    poses: [[0,0,0,0],[.25,-4,-8,1.2],[.4,-4,-8,1.2],[.72,0,0,0],[1,0,0,0]]
  }],
  qwen: [{
    rect: [657, 354, 306, 308], pivot: [901, 586], fade: [850, 530, 895, 574], seconds: 5.2,
    backdrop: [686, 407, 857, 532, [0,'#4b3985'], [.28,'#53499b'], [.7,'#64569d'], [1,'#565390']],
    path: `M681 380 Q699 381 702 388 L751 410 L773 394 Q775 401 766 413 L779 418 L791 416 L789 424
      Q843 438 867 487 Q887 518 911 538 L928 599 L898 622 L841 530 Q809 516 750 501 L740 481
      L707 451 L696 404Z M719 404 L729 442 L744 419Z M762 461 L808 468 L778 442Z`,
    poses: [[0,0,0,0],[.26,-2,-4,.77],[.46,-2,-4,.77],[.76,0,0,0],[1,0,0,0]]
  }],
  mimo: [{
    rect: [1032, 512, 368, 296], pivot: [1345, 721], fade: [1260, 690, 1337, 715], seconds: 4.3,
    backdrop: [1050, 568, 1261, 723, [0,'#975629'], [.6,'#6b4330'], [1,'#473130']],
    path: `M1059 587 L1101 555 L1143 537 Q1152 535 1167 538 L1210 544 Q1232 543 1238 559 L1284 654
      Q1302 669 1340 678 L1368 704 L1343 781 L1297 746 Q1232 728 1207 694 Q1191 690 1168 668
      Q1143 656 1099 647 Q1082 639 1102 627 L1168 617 L1196 619 L1161 597 L1098 625 Q1071 635 1075 623
      L1103 595 L1148 570 L1179 573 L1142 568 L1074 591 Q1060 594 1059 587Z`,
    poses: [[0,0,0,0],[.3,-3,-4,1.4],[.45,-3,-4,1.4],[.68,0,0,0],[.82,-1,-1,.5],[1,0,0,0]]
  }],
  letter: [{
    rect: [802, 468, 352, 350], pivot: [1037, 783], fade: [1045, 680, 1112, 680], seconds: 4.8,
    backdrop: [920, 495, 921, 785, [0,'#572d55'], [.24,'#45245d'], [.48,'#9553a6'], [.7,'#b06aa9'], [.81,'#692f53'], [.85,'#a85e56'], [.91,'#f3aa88'], [1,'#ffefcd']],
    path: `M830 488 Q835 494 863 509 Q907 529 932 557 L933 553 L951 579 L953 573 L971 620 L971 635
      L980 658 L1007 669 Q1058 627 1104 675 L1137 707 L1117 728 L1087 731 L1021 736
      L1039 785 L1013 753 Q977 768 941 765 Q907 757 910 732 L902 701 Q903 682 919 668
      Q922 638 940 640 L964 649 L960 641 L905 619 L894 612 L907 609 L879 594 L862 576 L872 578
      L848 549 L841 528Z`,
    poses: [[0,0,0,0],[.09,0,0,0],[.15,4,-5,-.65],[.2,6,1,-.95],[.26,10,-4,-1.23],[.31,12,1,-1.65],
      [.41,14,-3,-1.97],[.5,16,0,-2.21],[.58,13,-8,-1.98],[.76,0,-5,-.1],[.83,0,0,0],[1,0,0,0]]
  }]
}

function layer(width: number, height: number) {
  const el = document.createElement('canvas')
  el.width = width
  el.height = height
  el.style.cssText = 'position:absolute;inset:0;width:100%;height:100%'
  const ctx = el.getContext('2d')
  if (!ctx) throw new Error('No 2D canvas')
  return ctx
}

const actions: Animation[] = []
function prepare(image: HTMLImageElement, arm: Arm) {
  const [x, y, width, height] = arm.rect
  const group = document.createElement('div')
  group.style.cssText = `position:absolute;left:${x / 16.72}%;top:${y / 9.41}%;width:${width / 16.72}%;height:${height / 9.41}%`
  const cut = layer(width, height)
  const base = layer(width, height)
  const outline = new Path2D(arm.path)
  // Only a few pixels behind the rim become visible. Their sampled sky or
  // desk colours are painted inside the contour, never stretched from skin.
  const [x0, y0, x1, y1, ...stops] = arm.backdrop
  base.translate(-x, -y)
  const fill = base.createLinearGradient(x0, y0, x1, y1)
  for (const [stop, color] of stops) fill.addColorStop(stop, color)
  base.fillStyle = base.strokeStyle = fill
  base.lineWidth = 6
  base.lineJoin = 'round'
  base.fill(outline, 'evenodd')
  base.stroke(outline)
  base.canvas.style.filter = 'blur(1.5px)'
  cut.translate(-x, -y)
  cut.save()
  cut.clip(outline, 'evenodd')
  cut.drawImage(image, 0, 0)
  cut.restore()
  if (props.art === 'letter') {
    const nib = cut.createRadialGradient(1037, 783, 0, 1037, 783, 21)
    nib.addColorStop(0, '#fffef9')
    nib.addColorStop(.18, '#ffcd68c9')
    nib.addColorStop(1, '#ff991500')
    cut.fillStyle = nib
    cut.fillRect(1016, 762, 42, 42)
  }
  // Crossfade once across the stationary sleeve seam, never across the hand.
  const [ax, ay, bx, by] = arm.fade
  const angle = Math.atan2((bx - ax), (ay - by))
  const xWeight = Math.sin(angle), yWeight = -Math.cos(angle)
  const extent = width * Math.abs(xWeight) + height * Math.abs(yWeight)
  const stop = (xPos: number, yPos: number) => 50 + 100 *
    ((xPos - x - width / 2) * xWeight + (yPos - y - height / 2) * yWeight) / extent
  group.style.maskImage = `linear-gradient(${angle}rad,black ${stop(ax, ay)}%,transparent ${stop(bx, by)}%)`
  group.append(base.canvas, cut.canvas)
  surface.value!.append(group)
  cut.canvas.style.transformOrigin = `${(arm.pivot[0] - x) / width * 100}% ${(arm.pivot[1] - y) / height * 100}%`
  const frames = arm.poses.map(([offset, dx, dy, angle]) => ({
    offset, easing: 'cubic-bezier(.37,0,.32,1)',
    transform: `translate(${100 * dx / width}%,${100 * dy / height}%) rotate(${angle}deg)`
  }))
  actions.push(cut.canvas.animate(frames, { duration: arm.seconds * 1000, iterations: Infinity }))
}

let reduced: MediaQueryList | undefined
let disposed = false
function update() {
  ready.value = actions.length > 0 && !reduced?.matches
  for (const motion of actions) {
    if (ready.value && !props.paused && !document.hidden) motion.play()
    else motion.pause()
  }
}
watch(() => props.paused, update)
onMounted(async () => {
  const targets = arms[props.art]
  const image = surface.value?.previousElementSibling
  if (!Array.isArray(targets) || !(image instanceof HTMLImageElement)) return
  reduced = matchMedia('(prefers-reduced-motion: reduce)')
  try {
    await image.decode()
    if (disposed || image.naturalWidth !== 1672 || image.naturalHeight !== 941) return
    for (const target of targets) prepare(image, target)
  } catch {
    // The unchanged, decoded plate remains visible without Canvas / WAAPI.
    for (const motion of actions) motion.cancel()
    actions.length = 0
    return
  }
  document.addEventListener('visibilitychange', update)
  reduced.addEventListener('change', update)
  update()
})
onBeforeUnmount(() => {
  disposed = true
  document.removeEventListener('visibilitychange', update)
  reduced?.removeEventListener('change', update)
  for (const motion of actions) motion.cancel()
})
</script>

<template>
  <div v-show="ready" ref="surface" class="stage-motion" :class="{ ready }" aria-hidden="true"></div>
</template>

<style scoped>
.stage-motion { position: absolute; inset: 0; pointer-events: none; }
@media (prefers-reduced-motion: reduce) { .stage-motion { display: none; } }
</style>
