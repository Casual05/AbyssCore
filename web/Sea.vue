<script setup lang="ts">
defineProps<{ login?: boolean }>();
</script>
<template>
  <div aria-hidden="true" class="ocean">
    <img src="./europa.png" alt="" fetchpriority="high" />
    <div class="drift">
      <i
        v-for="n in 38"
        :key="n"
        :style="{
          left: ((n * 71) % 100) + '%',
          top: ((n * n * 7) % 99) + '%',
          animationDelay: -n * 0.89 + 's',
          animationDuration: 10 + (n % 9) + 's',
          width: (n % 3) + 1 + 'px',
        }"
      ></i>
    </div>
  </div>
</template>
<style scoped>
.ocean {
  overflow: hidden;
  pointer-events: none;
}
img {
  height: 100%;
  width: 100%;
  object-fit: cover;
  object-position: 42% 50%;
  display: block;
}
.drift {
  position: absolute;
  inset: 0;
  overflow: hidden;
}
i {
  display: block;
  aspect-ratio: 1;
  background: #cef9ff;
  border-radius: 100%;
  position: absolute;
  box-shadow: 0 0 5px #b6f6ff9c;
  animation: snow 12s linear infinite;
  opacity: 0.3;
}
@keyframes snow {
  0% {
    opacity: 0;
    transform: translate(20px, 55px);
  }
  36% {
    opacity: 0.7;
  }
  100% {
    opacity: 0;
    transform: translate(-34px, -105px);
  }
}
.login img {
  object-position: 65% center;
}
@media (max-width: 620px) {
  .hero img {
    object-position: 57% center;
  }
}
</style>
