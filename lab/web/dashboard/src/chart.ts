import {
  createChart,
  type AreaData,
  type IChartApi,
  type ISeriesApi,
  type Time,
} from 'lightweight-charts';

export type ChartController = {
  chart: IChartApi;
  series: ISeriesApi<'Area'>;
  setData: (points: { time: number; value: number }[]) => void;
  setPreviousClose: (price: number | null) => void;
};

export function createAreaChart(container: HTMLElement, positive: boolean): ChartController {
  const lineColor = positive ? '#0d652d' : '#c5221f';
  const topColor = positive ? 'rgba(13, 101, 45, 0.25)' : 'rgba(197, 34, 31, 0.25)';
  const bottomColor = positive ? 'rgba(13, 101, 45, 0.02)' : 'rgba(197, 34, 31, 0.02)';

  const chart = createChart(container, {
    layout: {
      background: { color: '#ffffff' },
      textColor: '#5f6368',
      fontFamily: "'Google Sans', system-ui, sans-serif",
      fontSize: 11,
    },
    grid: {
      vertLines: { visible: false },
      horzLines: { color: '#e8eaed' },
    },
    rightPriceScale: {
      borderVisible: false,
      scaleMargins: { top: 0.1, bottom: 0.1 },
    },
    timeScale: {
      borderVisible: false,
      timeVisible: true,
      secondsVisible: false,
      fixLeftEdge: true,
      fixRightEdge: true,
    },
    crosshair: {
      vertLine: { labelVisible: true },
      horzLine: { visible: false },
    },
  });

  const series = chart.addAreaSeries({
    lineColor,
    topColor,
    bottomColor,
    lineWidth: 2,
    priceLineVisible: true,
    lastValueVisible: true,
  });

  let prevLine: ReturnType<ISeriesApi<'Area'>['createPriceLine']> extends infer T ? T : never;

  const resize = () => {
    chart.applyOptions({
      width: container.clientWidth,
      height: container.clientHeight,
    });
  };
  resize();
  window.addEventListener('resize', resize);

  return {
    chart,
    series,
    setData(points) {
      const data: AreaData[] = points.map((p) => ({
        time: p.time as Time,
        value: p.value,
      }));
      series.setData(data);
      chart.timeScale().fitContent();
    },
    setPreviousClose(price) {
      if (prevLine) {
        series.removePriceLine(prevLine);
        prevLine = undefined as never;
      }
      if (price == null) return;
      prevLine = series.createPriceLine({
        price,
        color: '#9aa0a6',
        lineWidth: 1,
        lineStyle: 2,
        axisLabelVisible: true,
        title: 'Cierre anterior',
      });
    },
  };
}

export function updateChartColors(controller: ChartController, positive: boolean) {
  const lineColor = positive ? '#0d652d' : '#c5221f';
  const topColor = positive ? 'rgba(13, 101, 45, 0.25)' : 'rgba(197, 34, 31, 0.25)';
  const bottomColor = positive ? 'rgba(13, 101, 45, 0.02)' : 'rgba(197, 34, 31, 0.02)';
  controller.series.applyOptions({ lineColor, topColor, bottomColor });
}
